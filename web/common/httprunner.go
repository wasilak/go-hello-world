package common

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
)

// HTTPRunner starts and stops a net/http server for the frameworks that serve
// a plain http.Handler (gorilla, chi, gin). Echo and fiber own their servers.
// The zero value is ready to use; all state is guarded by WebServer.MU.
type HTTPRunner struct {
	server *http.Server
	addr   string
}

// Start builds the handler, binds the listen address and serves in the background.
// A listen error (for example port in use) is returned, not swallowed.
func (h *HTTPRunner) Start(ctx context.Context, ws *WebServer, build func() http.Handler) error {
	ws.MU.Lock()
	defer ws.MU.Unlock()

	if ws.Running {
		slog.DebugContext(ctx, "Web server is already running")
		return nil
	}

	h.server = &http.Server{
		Addr:              ws.FrameworkOptions.ListenAddr,
		Handler:           build(),
		ReadHeaderTimeout: ws.FrameworkOptions.ReadHeaderTimeoutOrDefault(),
		IdleTimeout:       IdleTimeout,
	}

	ln, err := net.Listen("tcp", ws.FrameworkOptions.ListenAddr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", ws.FrameworkOptions.ListenAddr, err)
	}
	h.addr = ln.Addr().String()

	slog.DebugContext(ctx, "Starting server", "address", h.addr)
	go func(server *http.Server) {
		if err := server.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.ErrorContext(ctx, "Server exited with error", "error", err)
		}
	}(h.server)

	ws.Running = true
	return nil
}

// Stop gracefully stops the server. ctx bounds the wait for in-flight requests.
func (h *HTTPRunner) Stop(ctx context.Context, ws *WebServer) {
	ws.MU.Lock()
	defer ws.MU.Unlock()

	if !ws.Running {
		slog.DebugContext(ctx, "Web server is not running")
		return
	}

	slog.InfoContext(ctx, "Stopping web server")

	if err := h.server.Shutdown(ctx); err != nil {
		slog.ErrorContext(ctx, "Error stopping web server", "error", err)
	} else {
		slog.InfoContext(ctx, "Web server stopped successfully")
	}

	ws.Running = false
}

// Addr returns the bound address, empty before Start succeeded.
func (h *HTTPRunner) Addr(ws *WebServer) string {
	ws.MU.Lock()
	defer ws.MU.Unlock()
	return h.addr
}
