package web

import (
	"testing"

	"github.com/wasilak/go-hello-world/web/common"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// The echo tracing middleware must produce a span per request, skip /health,
// and leave request metrics to common.Instrument (no second recorder).
func TestEchoTracingSpans(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	t.Cleanup(func() { _ = provider.Shutdown(t.Context()) })

	baseURL, _ := startTestServer(t, "echo", func(o *common.FrameworkOptions) {
		o.OtelEnabled = true
		o.TraceProvider = provider
	})

	if status, _, _ := get(t, baseURL+"/", ""); status != 200 {
		t.Fatalf("GET /: status %d", status)
	}
	if status, _, _ := get(t, baseURL+"/health", ""); status != 200 {
		t.Fatalf("GET /health: status %d", status)
	}

	spans := recorder.Ended()
	if len(spans) != 1 {
		t.Fatalf("got %d spans, want 1 (/ traced, /health skipped)", len(spans))
	}
}
