package web

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/wasilak/go-hello-world/web/common"
)

// The root handler echoes request headers. Credentials must not be among them.
func TestRootDoesNotEchoCredentials(t *testing.T) {
	sensitive := map[string]string{
		"Authorization":       "Bearer token-value-1",
		"Cookie":              "session=cookie-value-2",
		"Proxy-Authorization": "Basic proxy-value-3",
		"Set-Cookie":          "sid=setcookie-value-4",
	}
	for _, framework := range testFrameworks {
		t.Run(framework, func(t *testing.T) {
			baseURL, _ := startTestServer(t, framework)

			req, _ := http.NewRequest(http.MethodGet, baseURL+"/", nil)
			for k, v := range sensitive {
				req.Header.Set(k, v)
			}
			req.Header.Set("X-Keep", "visible-value")
			resp, err := (&http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}).Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			raw, _ := io.ReadAll(resp.Body)
			body := string(raw)

			for k, v := range sensitive {
				if strings.Contains(body, v) || strings.Contains(strings.ToLower(body), strings.ToLower(k)) {
					t.Errorf("response still contains %s: %s", k, body)
				}
			}
			if !strings.Contains(body, "visible-value") {
				t.Errorf("other headers must stay: %s", body)
			}
		})
	}
}

// A client that never finishes its request headers must be disconnected (Slowloris, gosec G112).
func TestReadHeaderTimeout(t *testing.T) {
	for _, framework := range testFrameworks {
		t.Run(framework, func(t *testing.T) {
			server := newTestServer(framework, "127.0.0.1:0", func(o *common.FrameworkOptions) {
				o.ReadHeaderTimeout = 200 * time.Millisecond
			})
			if err := server.Start(context.Background()); err != nil {
				t.Fatal(err)
			}
			defer stopWithTimeout(context.Background(), server)

			conn, err := net.Dial("tcp", server.Addr())
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			if _, err := conn.Write([]byte("GET / HTTP/1.1\r\nHost: test\r\n")); err != nil { // headers never finished
				t.Fatal(err)
			}

			_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
			start := time.Now()
			_, err = io.ReadAll(conn) // returns when the server closes the connection
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				t.Fatalf("server kept the connection open for %s", time.Since(start))
			}
		})
	}
}

type captureHandler struct {
	mu      *sync.Mutex
	records *[]string
}

func (c captureHandler) Enabled(context.Context, slog.Level) bool { return true }
func (c captureHandler) Handle(_ context.Context, r slog.Record) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	*c.records = append(*c.records, r.Message)
	return nil
}
func (c captureHandler) WithAttrs([]slog.Attr) slog.Handler { return c }
func (c captureHandler) WithGroup(string) slog.Handler      { return c }

// The switch log line must say what really happened.
func TestSetFrameworkResponseLogsOutcome(t *testing.T) {
	var mu sync.Mutex
	var records []string
	previous := slog.Default()
	slog.SetDefault(slog.New(captureHandler{&mu, &records}))
	t.Cleanup(func() { slog.SetDefault(previous) })

	common.FrameworkChannel = make(chan string, 2)
	ws := &common.WebServer{Framework: "gorilla", FrameworkOptions: common.FrameworkOptions{
		Tracer:         newTestTracer(),
		LogLevelConfig: newTestLevelVar(),
	}}

	if _, err := ws.SetFrameworkResponse(context.Background(), "echo"); err != nil {
		t.Fatal(err)
	}
	if _, err := ws.SetFrameworkResponse(context.Background(), "gorilla"); err != nil {
		t.Fatal(err)
	}

	mu.Lock()
	defer mu.Unlock()
	var changed, notChanged int
	for _, m := range records {
		switch m {
		case "framework_changed":
			changed++
		case "framework_not_changed":
			notChanged++
		}
	}
	if changed != 1 || notChanged != 1 {
		t.Errorf("logged framework_changed=%d framework_not_changed=%d, want 1 and 1 (records: %v)", changed, notChanged, records)
	}
}
