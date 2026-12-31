package web

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/wasilak/go-hello-world/web/common"
)

// Start followed at once by Stop must not race or dereference nil (defect 4.4).
func TestStartStop(t *testing.T) {
	for _, framework := range testFrameworks {
		t.Run(framework, func(t *testing.T) {
			ctx := context.Background()
			for range 200 {
				server := newTestServer(framework, "127.0.0.1:0")
				server.Start(ctx)

				stopped := make(chan struct{})
				go func() {
					defer close(stopped)
					stopWithTimeout(ctx, server)
				}()
				select {
				case <-stopped:
				case <-time.After(10 * time.Second):
					t.Fatal("Stop did not return")
				}
			}
		})
	}
}

// Starting on a busy port must return an error and must not exit the process.
func TestStartReturnsListenError(t *testing.T) {
	for _, framework := range testFrameworks {
		t.Run(framework, func(t *testing.T) {
			ctx := context.Background()
			first := newTestServer(framework, "127.0.0.1:0")
			if err := first.Start(ctx); err != nil {
				t.Fatal(err)
			}
			defer stopWithTimeout(ctx, first)

			second := newTestServer(framework, first.Addr())
			err := second.Start(ctx)
			if err == nil {
				stopWithTimeout(ctx, second)
				t.Fatal("Start on a busy port returned nil")
			}
			if !strings.Contains(err.Error(), first.Addr()) {
				t.Errorf("error does not name the address: %v", err)
			}
		})
	}
}

// RunWebServer reports a start failure instead of exiting.
func TestRunWebServerReturnsStartError(t *testing.T) {
	ctx := context.Background()
	blocker := newTestServer("gorilla", "127.0.0.1:0")
	if err := blocker.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer stopWithTimeout(ctx, blocker)

	common.FrameworkChannel = make(chan string)
	result := make(chan error, 1)
	go func() {
		result <- RunWebServer(ctx, common.FrameworkOptions{
			ListenAddr:     blocker.Addr(),
			Tracer:         newTestTracer(),
			TraceProvider:  newTestTraceProvider(),
			LogLevelConfig: newTestLevelVar(),
		})
	}()
	common.FrameworkChannel <- "echo"

	select {
	case err := <-result:
		if err == nil {
			t.Fatal("RunWebServer returned nil for a busy port")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("RunWebServer did not return after a start failure")
	}
}
