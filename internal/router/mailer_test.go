package router

import (
	"context"
	"testing"
	"time"

	"timebox-be/internal/config"
	"timebox-be/pkg/logger"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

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

func TestNewMailer_WithoutSMTP(t *testing.T) {
	t.Run("email verification required", func(t *testing.T) {
		cfg := &config.Config{}
		cfg.Security.EmailVerificationRequired = true
		if _, err := NewMailer(cfg); err == nil {
			t.Fatal("NewMailer returned no error, want one: verification needs SMTP")
		}
	})

	t.Run("sends nothing and logs only the kind", func(t *testing.T) {
		logs := observeLogs(t)
		mail, err := NewMailer(&config.Config{})
		if err != nil {
			t.Fatalf("NewMailer: %v", err)
		}
		if got := logs.FilterMessage("SMTP is not configured — no email is sent").Len(); got != 1 {
			t.Errorf("startup warning logged %d times, want 1", got)
		}

		_ = mail.SendPasswordResetCode("ada@example.com", "Ada", "731045", 15*time.Minute)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := mail.Wait(ctx); err != nil {
			t.Fatalf("Wait: %v", err)
		}

		skipped := logs.FilterField(zap.String("kind", "password_reset")).All()
		if len(skipped) != 1 {
			t.Fatalf("logged %d entries for the dropped email, want 1", len(skipped))
		}
		if fields := skipped[0].ContextMap(); len(fields) != 1 {
			t.Errorf("fields = %v, want only kind", fields)
		}
	})
}
