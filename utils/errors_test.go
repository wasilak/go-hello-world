package utils

import (
	"context"
	"errors"
	"log/slog"
	"testing"
)

type ctxKey struct{}

type ctxCapture struct{ got *context.Context }

func (c ctxCapture) Enabled(context.Context, slog.Level) bool { return true }
func (c ctxCapture) Handle(ctx context.Context, _ slog.Record) error {
	*c.got = ctx
	return nil
}
func (c ctxCapture) WithAttrs([]slog.Attr) slog.Handler { return c }
func (c ctxCapture) WithGroup(string) slog.Handler      { return c }

// LogError takes a context.Context and passes it on to the logger.
func TestLogErrorUsesGivenContext(t *testing.T) {
	var got context.Context
	previous := slog.Default()
	slog.SetDefault(slog.New(ctxCapture{&got}))
	t.Cleanup(func() { slog.SetDefault(previous) })

	ctx := context.WithValue(context.Background(), ctxKey{}, "marker")
	WrapError(errors.New("boom"), RuntimeError, "test failure").LogError(ctx)

	if got == nil || got.Value(ctxKey{}) != "marker" {
		t.Errorf("logger did not receive the context passed to LogError")
	}
}
