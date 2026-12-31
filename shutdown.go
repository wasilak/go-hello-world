package main

import (
	"context"
	"log/slog"
	"time"
)

type shutdownStep struct {
	name string
	fn   func(context.Context) error
}

// shutdown runs the steps in order with one shared deadline. The context passed
// to the steps is detached from ctx: ctx is already cancelled when shutdown
// starts, and a cancelled context would stop every step before it flushes.
func shutdown(ctx context.Context, timeout time.Duration, steps ...shutdownStep) {
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), timeout)
	defer cancel()

	for _, step := range steps {
		if err := step.fn(shutdownCtx); err != nil {
			slog.ErrorContext(shutdownCtx, "Shutdown step failed", "step", step.name, "error", err)
		}
	}
}
