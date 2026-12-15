package email

import (
	"fmt"
	"html"
	"strings"
	"testing"
	"time"

	"timebox-be/pkg/logger"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

// templateNames is every template the senders use
var templateNames = []string{
	"verification_code.html",
	"reset_password_code.html",
	"password_changed.html",
	"account_locked.html",
	"welcome.html",
	"email_change_code.html",
	"email_changed.html",
	"account_closed.html",
	"google_linked.html",
	"google_unlinked.html",
}

// codeTemplateNames is the templates that show a one-time code
var codeTemplateNames = []string{
	"verification_code.html",
	"reset_password_code.html",
	"email_change_code.html",
}

// observeLogs sends the package logger's entries, debug included, to the
// returned observer until the test ends
func observeLogs(t *testing.T) *observer.ObservedLogs {
	t.Helper()
	core, logs := observer.New(zapcore.DebugLevel)
	prev := logger.Log
	logger.Log = zap.New(core)
	t.Cleanup(func() { logger.Log = prev })
	return logs
}

// noOpCase is one NoOpEmailService method, the kind it must log, and the
// values its log entry must not carry besides the address and the name
type noOpCase struct {
	kind    string
	secrets []string
	send    func(s *NoOpEmailService, to, name string) error
}

func noOpCases() []noOpCase {
	return []noOpCase{
		{"verification", []string{"482916"}, func(s *NoOpEmailService, to, name string) error {
			return s.SendVerificationCode(to, name, "482916", 15*time.Minute)
		}},
		{"password_reset", []string{"731045"}, func(s *NoOpEmailService, to, name string) error {
			return s.SendPasswordResetCode(to, name, "731045", 15*time.Minute)
		}},
		{"email_change", []string{"905127"}, func(s *NoOpEmailService, to, name string) error {
			return s.SendEmailChangeCode(to, name, "905127", 15*time.Minute)
		}},
		{"welcome", nil, (*NoOpEmailService).SendWelcomeEmail},
		{"account_locked", nil, func(s *NoOpEmailService, to, name string) error {
			return s.SendAccountLockedEmail(to, name, 30*time.Minute)
		}},
		{"password_changed", nil, (*NoOpEmailService).SendPasswordChangedEmail},
		{"email_changed", []string{"ada@new.example.com"}, func(s *NoOpEmailService, to, name string) error {
			return s.SendEmailChangedEmail(to, name, "ada@new.example.com")
		}},
		{"account_closed", nil, (*NoOpEmailService).SendAccountClosedEmail},
		{"google_linked", []string{"ada.lovelace@gmail.com"}, func(s *NoOpEmailService, to, name string) error {
			return s.SendGoogleLinkedEmail(to, name, "ada.lovelace@gmail.com")
		}},
		{"google_unlinked", []string{"ada.lovelace@gmail.com"}, func(s *NoOpEmailService, to, name string) error {
			return s.SendGoogleUnlinkedEmail(to, name, "ada.lovelace@gmail.com")
		}},
	}
}

// Without SMTP each email is dropped and only its kind reaches the log —
// never the address, the name, or the code: staging logs are readable by
// people who must not be able to take over an account with a logged code.
func TestNoOpEmailService_LogsKindOnly(t *testing.T) {
	const to, name = "ada@example.com", "Ada Lovelace"
	service := &NoOpEmailService{}

	for _, tc := range noOpCases() {
		t.Run(tc.kind, func(t *testing.T) {
			logs := observeLogs(t)
			if err := tc.send(service, to, name); err != nil {
				t.Fatalf("returned error: %v, want nil", err)
			}
			entries := logs.All()
			if len(entries) != 1 {
				t.Fatalf("logged %d entries, want 1", len(entries))
			}
			assertKindOnly(t, entries[0], tc.kind, append([]string{to, name}, tc.secrets...))
		})
	}
}

// assertKindOnly checks that entry is a debug entry whose only field is
// kind, and that none of secrets appears in it
func assertKindOnly(t *testing.T, entry observer.LoggedEntry, kind string, secrets []string) {
	t.Helper()
	if entry.Level != zapcore.DebugLevel {
		t.Errorf("level = %s, want debug", entry.Level)
	}
	fields := entry.ContextMap()
	if len(fields) != 1 || fields["kind"] != kind {
		t.Errorf("fields = %v, want only kind=%q", fields, kind)
	}
	logged := entry.Message + fmt.Sprint(fields)
	for _, secret := range secrets {
		if strings.Contains(logged, secret) {
			t.Errorf("log entry carries %q: %s", secret, logged)
		}
	}
}

func TestTemplates_Embedded(t *testing.T) {
	for _, name := range templateNames {
		if templates.Lookup(name) == nil {
			t.Errorf("template %s is not embedded", name)
		}
	}
	if got, want := len(templates.Templates()), len(templateNames); got != want {
		t.Errorf("embedded %d templates, want %d", got, want)
	}
}

func TestRenderTemplate(t *testing.T) {
	data := templateData{
		Name:         "Ada Lovelace",
		AppName:      "Acme Planner",
		AppURL:       "https://app.example.com",
		Code:         "482916",
		NewEmail:     "ada@new.example.com",
		GoogleEmail:  "ada.lovelace@gmail.com",
		Duration:     "48 hours",
		SupportEmail: "help@example.com",
		Year:         2031,
	}

	// What each template must show beyond the shared name / app / footer.
	// The code stands alone in its box: nothing inserted between the digits.
	specific := map[string][]string{
		"verification_code.html":   {`<div class="code">482916</div>`, "This code expires in 48 hours."},
		"reset_password_code.html": {`<div class="code">482916</div>`, "This code expires in 48 hours.", "you can ignore this email"},
		"password_changed.html":    nil,
		"account_locked.html":      {"unlocked in 48 hours"},
		"welcome.html":             {"<title>Welcome to Acme Planner</title>", `href="https://app.example.com"`},
		"email_change_code.html":   {`<div class="code">482916</div>`, "This code expires in 48 hours.", "you can safely ignore this email"},
		"email_changed.html":       {"ada@new.example.com"},
		"account_closed.html":      {"Your Acme Planner account has been closed"},
		"google_linked.html":       {"The Google account <strong>ada.lovelace@gmail.com</strong> can now sign in", "Reset your password"},
		"google_unlinked.html":     {"The Google account <strong>ada.lovelace@gmail.com</strong> can no longer sign in", "Reset your password"},
	}

	for _, name := range templateNames {
		t.Run(name, func(t *testing.T) {
			body, err := renderTemplate(name, data)
			if err != nil {
				t.Fatalf("renderTemplate() error = %v", err)
			}

			want := append([]string{
				"Hi Ada Lovelace,",
				"The Acme Planner",
				"© 2031 Acme Planner. All rights reserved.",
				`href="mailto:help@example.com"`,
			}, specific[name]...)
			for _, s := range want {
				if !strings.Contains(body, s) {
					t.Errorf("rendered %s does not contain %q", name, s)
				}
			}

			// The app name comes from data only: no default or leftover brand.
			if strings.Contains(body, DefaultAppName) {
				t.Errorf("rendered %s contains %q although AppName is %q", name, DefaultAppName, data.AppName)
			}
			if strings.Contains(body, "{{") {
				t.Errorf("rendered %s contains an unexecuted action", name)
			}
		})
	}
}

// The code emails carry the code only: no link or button to click,
// although the app URL is at hand.
func TestRenderTemplate_CodeEmailsHaveNoLink(t *testing.T) {
	data := templateData{
		Name:    "Ada",
		AppName: DefaultAppName,
		AppURL:  "https://app.example.com",
		Code:    "482916",
		Year:    2031,
	}
	for _, name := range codeTemplateNames {
		body, err := renderTemplate(name, data)
		if err != nil {
			t.Fatalf("renderTemplate(%s) error = %v", name, err)
		}
		for _, s := range []string{"https://app.example.com", "href=", `class="button"`} {
			if strings.Contains(body, s) {
				t.Errorf("%s contains %q", name, s)
			}
		}
	}
}

func TestRenderTemplate_EscapesData(t *testing.T) {
	body, err := renderTemplate("welcome.html", templateData{
		Name:    `<script>alert("x")</script>`,
		AppName: DefaultAppName,
		AppURL:  "https://app.example.com",
		Year:    2031,
	})
	if err != nil {
		t.Fatalf("renderTemplate() error = %v", err)
	}
	if strings.Contains(body, "<script>") {
		t.Error("user-controlled name was rendered unescaped")
	}
	if !strings.Contains(html.UnescapeString(body), `<script>alert("x")</script>`) {
		t.Error("escaped name is missing from the body")
	}
}

func TestRenderTemplate_WithoutSupportEmail(t *testing.T) {
	for _, name := range templateNames {
		body, err := renderTemplate(name, templateData{AppName: DefaultAppName, Year: 2031})
		if err != nil {
			t.Fatalf("renderTemplate(%s) error = %v", name, err)
		}
		if strings.Contains(body, "mailto:") || strings.Contains(body, "Need help?") {
			t.Errorf("%s renders the support line without a support email", name)
		}
	}
}

func TestRenderTemplate_Unknown(t *testing.T) {
	if _, err := renderTemplate("missing.html", templateData{}); err == nil {
		t.Error("renderTemplate() of an unknown template: error = nil")
	}
}

func TestFormatDuration(t *testing.T) {
	tests := map[time.Duration]string{
		48 * time.Hour:   "48 hours",
		time.Hour:        "1 hour",
		30 * time.Minute: "30 minutes",
		time.Minute:      "1 minute",
		90 * time.Minute: "90 minutes",
		45 * time.Second: "45s",
	}
	for d, want := range tests {
		if got := FormatDuration(d); got != want {
			t.Errorf("FormatDuration(%s) = %q, want %q", d, got, want)
		}
	}
}
