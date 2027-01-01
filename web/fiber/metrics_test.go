package fiber

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

func newMetricsApp(t *testing.T) (*fiber.App, *metrics) {
	t.Helper()
	m := newMetrics("test-app")
	app := fiber.New()
	app.Use(m.middleware)
	app.Get("/users/:id", func(c fiber.Ctx) error { return c.SendString("ok") })
	app.Get("/boom", func(c fiber.Ctx) error { return fiber.NewError(http.StatusTeapot, "teapot") })
	return app, m
}

func do(t *testing.T, app *fiber.App, path string) int {
	t.Helper()
	resp, err := app.Test(httptest.NewRequest(http.MethodGet, path, nil))
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	_ = resp.Body.Close()
	return resp.StatusCode
}

func TestMetricsUseRouteTemplate(t *testing.T) {
	app, m := newMetricsApp(t)

	do(t, app, "/users/1")
	do(t, app, "/users/2")

	if got := testutil.ToFloat64(m.requests.WithLabelValues("200", "GET", "/users/:id")); got != 2 {
		t.Fatalf("requests for /users/:id = %v, want 2 (template, not the raw path)", got)
	}
	if n := testutil.CollectAndCount(m.requests); n != 1 {
		t.Fatalf("got %d request series, want 1", n)
	}
}

func TestMetricsSkipUnmatchedPaths(t *testing.T) {
	app, m := newMetricsApp(t)

	if status := do(t, app, "/nope"); status != http.StatusNotFound {
		t.Fatalf("GET /nope = %d, want 404", status)
	}
	if n := testutil.CollectAndCount(m.requests); n != 0 {
		t.Fatalf("unmatched path created %d series (label cardinality)", n)
	}
}

func TestMetricsRecordErrorStatus(t *testing.T) {
	app, m := newMetricsApp(t)

	do(t, app, "/boom")

	if got := testutil.ToFloat64(m.requests.WithLabelValues("418", "GET", "/boom")); got != 1 {
		t.Fatalf("418 count = %v, want 1", got)
	}
	if n := testutil.CollectAndCount(m.duration); n != 1 {
		t.Fatalf("duration series = %d, want 1", n)
	}
}

func TestMetricsInFlightReturnsToZero(t *testing.T) {
	app, m := newMetricsApp(t)

	do(t, app, "/users/1")

	if got := testutil.ToFloat64(m.inFlight.WithLabelValues("GET")); got != 0 {
		t.Fatalf("in flight = %v, want 0", got)
	}
}

func TestMetricsHandlerServesRuntimeCollectors(t *testing.T) {
	app, m := newMetricsApp(t)
	do(t, app, "/users/1")
	rec := httptest.NewRecorder()
	m.handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	body, _ := io.ReadAll(rec.Body)

	for _, name := range []string{"go_goroutines", "process_cpu_seconds_total", "http_requests_in_progress_total"} {
		if !strings.Contains(string(body), name) {
			t.Errorf("/metrics lacks %s", name)
		}
	}
}
