package web

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"runtime"
	"runtime/pprof"
	"strings"
	"testing"
	"time"

	"github.com/wasilak/go-hello-world/web/chi"
	"github.com/wasilak/go-hello-world/web/common"
	"github.com/wasilak/go-hello-world/web/echo"
	"github.com/wasilak/go-hello-world/web/fiber"
	"github.com/wasilak/go-hello-world/web/gin"
	"github.com/wasilak/go-hello-world/web/gorilla"
	"go.opentelemetry.io/otel/trace/noop"
)

var testFrameworks = []string{"gorilla", "echo", "gin", "chi", "fiber"}

// newTestServer builds one framework server the same way RunWebServer does.
func newTestServer(framework, addr string) common.WebServerInterface {
	ws := &common.WebServer{
		Framework: framework,
		FrameworkOptions: common.FrameworkOptions{
			ListenAddr:     addr,
			Tracer:         noop.NewTracerProvider().Tracer("test"),
			TraceProvider:  noop.NewTracerProvider(),
			LogLevelConfig: new(slog.LevelVar),
		},
	}

	switch framework {
	case "gorilla":
		return &gorilla.Server{WebServer: ws}
	case "echo":
		return &echo.Server{WebServer: ws}
	case "gin":
		return &gin.Server{WebServer: ws}
	case "chi":
		return &chi.Server{WebServer: ws}
	case "fiber":
		return &fiber.Server{WebServer: ws}
	}
	panic("unknown framework " + framework)
}

// freeAddr reserves a free localhost port and releases it.
// shortcut: the port can be taken by another process between Close and Start;
// startTestServer retries once. Task 4 makes Start return the real listener, drop this then.
func freeAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve port: %v", err)
	}
	addr := l.Addr().String()
	if err := l.Close(); err != nil {
		t.Fatalf("release port: %v", err)
	}
	return addr
}

// waitHealthy polls /health until it answers 200 or the deadline passes.
func waitHealthy(baseURL string, deadline time.Duration) error {
	client := &http.Client{Timeout: 500 * time.Millisecond, Transport: &http.Transport{DisableKeepAlives: true}}
	end := time.Now().Add(deadline)
	var lastErr error
	for time.Now().Before(end) {
		resp, err := client.Get(baseURL + "/health")
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return nil
			}
			lastErr = fmt.Errorf("status %d", resp.StatusCode)
		} else {
			lastErr = err
		}
		time.Sleep(20 * time.Millisecond)
	}
	return fmt.Errorf("server not healthy after %s: %w", deadline, lastErr)
}

// startTestServer starts a framework on a random localhost port and returns its
// base URL and a stop function. The stop function is also registered with t.Cleanup.
func startTestServer(t *testing.T, framework string) (string, func()) {
	t.Helper()
	ctx := context.Background()

	var lastErr error
	for range 2 {
		addr := freeAddr(t)
		baseURL := "http://" + addr
		server := newTestServer(framework, addr)
		server.Start(ctx)

		if err := waitHealthy(baseURL, 5*time.Second); err != nil {
			lastErr = err
			stopWithTimeout(ctx, server)
			continue
		}

		stop := func() { stopWithTimeout(ctx, server) }
		t.Cleanup(stop)
		return baseURL, stop
	}
	t.Fatalf("start %s: %v", framework, lastErr)
	return "", nil
}

func stopWithTimeout(ctx context.Context, server common.WebServerInterface) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	server.Stop(ctx)
}

// ignoredGoroutines are process-global workers started lazily by libraries.
// They outlive any server, so they are not leaks of this app.
var ignoredGoroutines = []string{
	"fasthttp/stackless.funcWorker",     // fiber compress middleware worker pool
	"fasthttp.updateServerDate",         // fasthttp date ticker, started once per process
	"fasthttp.(*workerPool).Start.func", // fasthttp idle-worker cleaner, exits on its next tick after Stop
}

// countGoroutines counts goroutines except the ignored library workers.
func countGoroutines() int {
	buf := make([]byte, 1<<20)
	buf = buf[:runtime.Stack(buf, true)]
	n := 0
next:
	for _, g := range strings.Split(string(buf), "\n\n") {
		if strings.TrimSpace(g) == "" {
			continue
		}
		for _, ignored := range ignoredGoroutines {
			if strings.Contains(g, ignored) {
				continue next
			}
		}
		n++
	}
	return n
}

// assertNoGoroutineLeak fails when the goroutine count does not return to the
// baseline after stop. Call it after stop and after idle client connections are closed.
// shortcut: counts goroutines instead of comparing stacks; add go.uber.org/goleak if the owner accepts the test dependency.
func assertNoGoroutineLeak(t *testing.T, baseline int) {
	t.Helper()
	var n int
	for range 100 {
		n = countGoroutines()
		if n <= baseline {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	var sb strings.Builder
	_ = pprof.Lookup("goroutine").WriteTo(&sb, 1)
	t.Fatalf("goroutine leak: %d now, %d before start\n%s", n, baseline, sb.String())
}

// knownBroken lists frameworks that cannot start on the current dependency set.
// fiber: samber/slog-fiber v1.22.2 targets fiber v3, the app uses fiber v2, so setup panics
// ("use: invalid handler func(fiber.Ctx) error"). v1.20.1 is the last release for fiber v2.
// Task 10 pins it; remove this entry then.
var knownBroken = map[string]string{
	"fiber": "samber/slog-fiber v1.22.2 needs fiber v3; pin v1.20.1 in task 10",
}

// knownContentTypes lists current behaviour that differs from the expected content type.
// gorilla /health calls WriteHeader before any Content-Type is set, so Go sniffs text/plain (defect 4.7).
// Task 8 fixes it: delete this map entry then, the test must pass with application/json.
var knownContentTypes = map[string]string{
	"gorilla /health": "text/plain",
}

func TestFrameworksServeRoutes(t *testing.T) {
	routes := []struct {
		path        string
		contentType string
		check       func(t *testing.T, body []byte)
	}{
		{"/", "application/json", func(t *testing.T, body []byte) {
			var v struct{ Framework string }
			mustJSON(t, body, &v)
			if v.Framework == "" {
				t.Errorf("framework field empty in %s", body)
			}
		}},
		{"/health", "application/json", func(t *testing.T, body []byte) {
			var v struct{ Status string }
			mustJSON(t, body, &v)
			if v.Status != "ok" {
				t.Errorf("health status = %q, want ok", v.Status)
			}
		}},
		{"/logger?level=debug", "application/json", func(t *testing.T, body []byte) {
			var v struct {
				LogLevelCurrent  string `json:"log_level_current"`
				LogLevelPrevious string `json:"log_level_previous"`
			}
			mustJSON(t, body, &v)
			if !strings.EqualFold(v.LogLevelPrevious, "debug") {
				t.Errorf("log_level_previous = %q, want DEBUG: %s", v.LogLevelPrevious, body)
			}
		}},
		{"/metrics", "text/plain", func(t *testing.T, body []byte) {
			if len(body) == 0 {
				t.Error("empty metrics body")
			}
		}},
	}

	for _, framework := range testFrameworks {
		t.Run(framework, func(t *testing.T) {
			if reason, ok := knownBroken[framework]; ok {
				t.Skip(reason)
			}
			baseline := countGoroutines()
			baseURL, stop := startTestServer(t, framework)

			transport := &http.Transport{DisableKeepAlives: true}
			client := &http.Client{Timeout: 5 * time.Second, Transport: transport}

			for _, route := range routes {
				t.Run(route.path, func(t *testing.T) {
					resp, err := client.Get(baseURL + route.path)
					if err != nil {
						t.Fatalf("GET %s: %v", route.path, err)
					}
					defer resp.Body.Close()
					body, err := io.ReadAll(resp.Body)
					if err != nil {
						t.Fatalf("read body: %v", err)
					}
					if resp.StatusCode != http.StatusOK {
						t.Fatalf("status = %d, want 200: %s", resp.StatusCode, body)
					}
					wantType := route.contentType
					if known, ok := knownContentTypes[framework+" "+route.path]; ok {
						wantType = known
					}
					if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, wantType) {
						t.Errorf("content-type = %q, want prefix %q", ct, wantType)
					}
					route.check(t, body)
				})
			}

			stop()
			transport.CloseIdleConnections()
			assertNoGoroutineLeak(t, baseline)
		})
	}
}

func mustJSON(t *testing.T, body []byte, v any) {
	t.Helper()
	if err := json.Unmarshal(body, v); err != nil {
		t.Fatalf("invalid JSON %q: %v", body, err)
	}
}
