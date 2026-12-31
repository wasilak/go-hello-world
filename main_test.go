package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/wasilak/go-hello-world/utils"
	"github.com/wasilak/profilego"
	"github.com/wasilak/profilego/config"
	"github.com/wasilak/profilego/core"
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
