package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/wasilak/go-hello-world/utils"
	"github.com/wasilak/profilego"
	"github.com/wasilak/profilego/config"
	"github.com/wasilak/profilego/core"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

// TestProfilingStartsAgainstPlainHTTP mirrors the config built in main for -profiling-enabled
// with a plain http:// address. profilego >= v1.7 rejects http:// together with EnableTLS,
// and main must keep working without it.
func TestProfilingStartsAgainstPlainHTTP(t *testing.T) {
	stub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer stub.Close()

	cfg := config.Config{
		ApplicationName: utils.GetAppName(),
		ServerAddress:   stub.URL,
		Backend:         core.PyroscopeBackend,
		InitialState:    core.ProfilingEnabled,
	}

	if _, err := profilego.InitWithConfig(t.Context(), cfg); err != nil {
		t.Fatalf("InitWithConfig: %v", err)
	}

	stopCtx, cancel := context.WithTimeout(context.WithoutCancel(t.Context()), 5*time.Second)
	defer cancel()
	if err := profilego.Stop(stopCtx); err != nil {
		t.Fatalf("Stop: %v", err)
	}
}

// An unknown -web-framework must exit non-zero before anything starts and list the allowed names.
func TestUnknownWebFrameworkFlagExits(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "app")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}

	cmd := exec.CommandContext(t.Context(), bin, "-web-framework=bogus")
	out, err := cmd.CombinedOutput()
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 2 {
		t.Fatalf("err = %v, want exit code 2\n%s", err, out)
	}
	if !strings.Contains(string(out), "gorilla, echo, gin, chi, fiber") {
		t.Errorf("output lacks allowed names: %s", out)
	}
}

// countingExporter counts exported spans. tracetest.InMemoryExporter drops them on Shutdown.
type countingExporter struct{ exported atomic.Int32 }

func (c *countingExporter) ExportSpans(ctx context.Context, spans []sdktrace.ReadOnlySpan) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c.exported.Add(int32(len(spans)))
	return nil
}

func (c *countingExporter) Shutdown(context.Context) error { return nil }

// shutdown must hand live contexts to its steps even when the parent is already
// cancelled, otherwise the tracer provider cannot flush its spans.
func TestShutdownFlushesSpansAfterCancel(t *testing.T) {
	exporter := &countingExporter{}
	tp := sdktrace.NewTracerProvider(sdktrace.WithBatcher(exporter, sdktrace.WithBatchTimeout(time.Hour)))

	_, span := tp.Tracer("test").Start(context.Background(), "before-shutdown")
	span.End()

	cancelled, cancel := context.WithCancel(context.Background())
	cancel()

	var order []string
	shutdown(cancelled, 5*time.Second,
		shutdownStep{"first", func(c context.Context) error {
			order = append(order, "first")
			return c.Err()
		}},
		shutdownStep{"tracer", tp.Shutdown},
		shutdownStep{"last", func(context.Context) error { order = append(order, "last"); return nil }},
	)

	if got := exporter.exported.Load(); got != 1 {
		t.Errorf("exported spans = %d, want 1", got)
	}
	if len(order) != 2 || order[0] != "first" || order[1] != "last" {
		t.Errorf("steps ran as %v, want [first last]", order)
	}
}

// SIGTERM must end the process with exit code 0 (defect 4.3). Draining in-flight
// requests is covered by web.TestShutdownDrainsInFlightRequest.
func TestSIGTERMExitsZero(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "app")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	_ = l.Close() // shortcut: the port could be taken before the app binds it

	cmd := exec.Command(bin, "-listen-addr", addr, "-shutdown-timeout", "5s")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	t.Cleanup(func() { _ = cmd.Process.Kill() })

	deadline := time.Now().Add(10 * time.Second)
	for {
		resp, err := http.Get("http://" + addr + "/health")
		if err == nil {
			_ = resp.Body.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("app not healthy: %v", err)
		}
		time.Sleep(50 * time.Millisecond)
	}

	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}

	select {
	case err := <-exited:
		if err != nil {
			t.Errorf("exit: %v, want code 0", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("process did not exit after SIGTERM")
	}
}

// A busy listen address must stop the app with exit code 1 and a clear message (defect 4.4).
func TestBusyPortExitsOne(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "app")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, "-listen-addr", l.Addr().String()).CombinedOutput()
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
		t.Fatalf("err = %v, want exit code 1\n%s", err, out)
	}
	if !strings.Contains(string(out), "address already in use") {
		t.Errorf("output does not explain the failure:\n%s", out)
	}
}
