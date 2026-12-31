package common

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"go.opentelemetry.io/otel/trace/noop"
)

// A handler that wants to switch framework must not block forever once the
// application is shutting down and nobody reads the channel.
func TestSetFrameworkResponseDoesNotBlockAfterShutdown(t *testing.T) {
	FrameworkChannel = make(chan string) // no reader
	ValidFrameworks = []string{"gorilla", "echo"}
	appCtx, cancel := context.WithCancel(context.Background())
	ws := &WebServer{Framework: "gorilla", FrameworkOptions: FrameworkOptions{
		Tracer:         noop.NewTracerProvider().Tracer("test"),
		LogLevelConfig: new(slog.LevelVar),
		AppCtx:         appCtx,
	}}

	returned := make(chan struct{})
	go func() {
		defer close(returned)
		_, _ = ws.SetFrameworkResponse(context.Background(), "echo")
	}()

	cancel()
	select {
	case <-returned:
	case <-time.After(time.Second):
		t.Fatal("SetFrameworkResponse still blocked after the application context was cancelled")
	}
}
