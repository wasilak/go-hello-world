package web

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wasilak/go-hello-world/web/common"
)

// gateHandler wraps a slog handler and blocks the request logger when armed.
// Every framework logs a request after its handler ran and before the response is
// flushed, so a blocked log call keeps that request in flight.
type gateHandler struct {
	slog.Handler
	armed   *atomic.Bool
	entered chan struct{}
	release chan struct{}
}

func (g gateHandler) Handle(ctx context.Context, r slog.Record) error {
	if g.armed.Load() && isRequestRecord(r, "/health") {
		if g.armed.CompareAndSwap(true, false) {
			close(g.entered)
			<-g.release
		}
	}
	return g.Handler.Handle(ctx, r)
}

func (g gateHandler) WithAttrs(a []slog.Attr) slog.Handler {
	return gateHandler{g.Handler.WithAttrs(a), g.armed, g.entered, g.release}
}
func (g gateHandler) WithGroup(n string) slog.Handler {
	return gateHandler{g.Handler.WithGroup(n), g.armed, g.entered, g.release}
}

func isRequestRecord(r slog.Record, path string) bool {
	found := false
	r.Attrs(func(a slog.Attr) bool {
		if a.Key == "request" && a.Value.Kind() == slog.KindGroup {
			for _, sub := range a.Value.Group() {
				if sub.Key == "path" && sub.Value.String() == path {
					found = true
				}
			}
		}
		return !found
	})
	return found
}

// A request that is in flight when the context is cancelled must be answered,
// and RunWebServer must not return before it is (defect 4.3).
func TestShutdownDrainsInFlightRequest(t *testing.T) {
	for _, framework := range testFrameworks {
		t.Run(framework, func(t *testing.T) {
			gate := gateHandler{
				// not slog.Default().Handler(): after SetDefault it would loop through the log package
				Handler: slog.NewTextHandler(io.Discard, nil),
				armed:   new(atomic.Bool),
				entered: make(chan struct{}),
				release: make(chan struct{}),
			}
			previous := slog.Default()
			slog.SetDefault(slog.New(gate))
			t.Cleanup(func() { slog.SetDefault(previous) })

			addr := freeAddr(t)
			common.FrameworkChannel = make(chan string)

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := make(chan struct{})
			go func() {
				defer close(done)
				RunWebServer(ctx, common.FrameworkOptions{
					ListenAddr:      addr,
					Tracer:          newTestTracer(),
					TraceProvider:   newTestTraceProvider(),
					LogLevelConfig:  newTestLevelVar(),
					ShutdownTimeout: 5 * time.Second,
				})
			}()

			common.FrameworkChannel <- framework
			if err := waitHealthy("http://"+addr, 5*time.Second); err != nil {
				t.Fatal(err)
			}

			gate.armed.Store(true)
			type result struct {
				status int
				err    error
			}
			answered := make(chan result, 1)
			go func() {
				client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
				resp, err := client.Get("http://" + addr + "/health")
				if err != nil {
					answered <- result{err: err}
					return
				}
				_ = resp.Body.Close()
				answered <- result{status: resp.StatusCode}
			}()

			select {
			case <-gate.entered:
			case <-time.After(5 * time.Second):
				t.Fatal("request never reached the logger")
			}

			cancel() // the request is in flight now

			select {
			case <-done:
				t.Fatal("RunWebServer returned while a request was in flight")
			case <-time.After(300 * time.Millisecond):
			}

			close(gate.release)

			if res := <-answered; res.err != nil || res.status != http.StatusOK {
				t.Fatalf("in-flight request: status %d, err %v; want 200", res.status, res.err)
			}
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("RunWebServer did not return after the request finished")
			}
		})
	}
}
