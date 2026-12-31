package gorilla

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"

	"github.com/arl/statsviz"
	"github.com/gorilla/mux"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	sloghttp "github.com/samber/slog-http"
	"github.com/wasilak/go-hello-world/utils"
	"github.com/wasilak/go-hello-world/web/common"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gorilla/mux/otelmux"
)

type Server struct {
	Server *http.Server
	addr   string
	*common.WebServer
}

func (s *Server) setup(ctx context.Context) {
	router := mux.NewRouter()

	// Prometheus middleware and metrics endpoint
	router.Use(common.DefaultHTTPMetrics().Middleware(routeTemplate))
	router.Path("/metrics").Handler(promhttp.Handler())

	// Application-specific routes
	router.HandleFunc("/", s.rootHandler)
	router.HandleFunc("/health", s.healthHandler)
	router.HandleFunc("/logger", s.loggerHandler)
	router.HandleFunc("/framework", s.switchRoute)

	if s.FrameworkOptions.StatsvizEnabled {
		// Create statsviz server and register the handlers on the router
		srv, _ := statsviz.NewServer()

		slog.DebugContext(ctx, "Statsviz enabled", "address", "/debug/statsviz/")
		router.Methods("GET").Path("/debug/statsviz/ws").Name("GET /debug/statsviz/ws").HandlerFunc(srv.Ws())
		router.Methods("GET").PathPrefix("/debug/statsviz/").Name("GET /debug/statsviz/").Handler(srv.Index())
	}

	if s.FrameworkOptions.OtelEnabled {
		router.Use(otelmux.Middleware(utils.GetAppName()))
	}

	// Wrap the router with sloghttp middleware
	handler := sloghttp.Recovery(router)            // Recovery middleware
	handler = sloghttp.New(slog.Default())(handler) // Logging middleware

	s.Server = &http.Server{
		Addr:              s.FrameworkOptions.ListenAddr,
		ReadHeaderTimeout: s.FrameworkOptions.ReadHeaderTimeoutOrDefault(),
		IdleTimeout:       common.IdleTimeout,
		Handler:           handler,
	}
}

// Start sets the server up, binds the listen address and serves in the background.
// A listen error (for example port in use) is returned, not swallowed.
func (s *Server) Start(ctx context.Context) error {
	s.MU.Lock()
	defer s.MU.Unlock()

	if s.Running {
		slog.DebugContext(ctx, "Web server is already running")
		return nil
	}

	s.setup(ctx)

	ln, err := net.Listen("tcp", s.FrameworkOptions.ListenAddr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", s.FrameworkOptions.ListenAddr, err)
	}
	s.addr = ln.Addr().String()

	slog.DebugContext(ctx, "Starting server", "address", s.addr)
	go func() {
		if err := s.Server.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.ErrorContext(ctx, "Server exited with error", "error", err)
		}
	}()

	s.Running = true
	return nil
}

// Addr returns the bound address, empty before Start succeeded.
func (s *Server) Addr() string {
	s.MU.Lock()
	defer s.MU.Unlock()
	return s.addr
}

// Stop gracefully stops the web server.
func (s *Server) Stop(ctx context.Context) {
	s.MU.Lock()
	defer s.MU.Unlock()

	if !s.Running {
		slog.DebugContext(ctx, "Web server is not running")
		return
	}

	slog.InfoContext(ctx, "Stopping web server")

	if err := s.Server.Shutdown(ctx); err != nil {
		slog.ErrorContext(ctx, "Error stopping web server", "error", err)
	} else {
		slog.InfoContext(ctx, "Web server stopped successfully")
	}

	s.Running = false
}
