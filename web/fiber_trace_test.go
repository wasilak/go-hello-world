package web

import (
	"testing"

	"github.com/wasilak/go-hello-world/web/common"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// The fiber tracing middleware must use the configured provider and produce one
// span per request. /health is not skipped on fiber (it never was).
func TestFiberTracingSpans(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	t.Cleanup(func() { _ = provider.Shutdown(t.Context()) })

	baseURL, _ := startTestServer(t, "fiber", func(o *common.FrameworkOptions) {
		o.OtelEnabled = true
		o.TraceProvider = provider
	})
	before := len(recorder.Ended())

	if status, _, _ := get(t, baseURL+"/", ""); status != 200 {
		t.Fatalf("GET /: status %d", status)
	}

	if got := len(recorder.Ended()) - before; got != 1 {
		t.Fatalf("got %d spans for one request, want 1", got)
	}
}
