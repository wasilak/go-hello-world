package fiber

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"

	"github.com/arl/statsviz"
	"github.com/gofiber/adaptor/v2"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/compress"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/wasilak/go-hello-world/utils"
	"github.com/wasilak/go-hello-world/web/common"

	"github.com/ansrivas/fiberprometheus/v2"
	"github.com/gofiber/contrib/otelfiber/v2"

	slogfiber "github.com/samber/slog-fiber"
)

type Server struct {
	Server *fiber.App
	addr   string
	*common.WebServer
}

func (s *Server) setup(ctx context.Context) {

	// Initialize Fiber app
	s.Server = fiber.New(fiber.Config{
		DisableStartupMessage: true, // Disable the Fiber banner
		// shortcut: fasthttp has no separate header timeout, ReadTimeout also bounds the body read; switch when fiber adds one.
		ReadTimeout: s.FrameworkOptions.ReadHeaderTimeoutOrDefault(),
		IdleTimeout: common.IdleTimeout,
	})

	// Register Go runtime metrics only if not already registered
	goCollector := collectors.NewGoCollector()
	processCollector := collectors.NewProcessCollector(collectors.ProcessCollectorOpts{})

	// Use shared utility to prevent duplicate registration
	common.RegisterCollectorIfNotRegistered(goCollector)
	common.RegisterCollectorIfNotRegistered(processCollector)

	// Prometheus Middleware
	prometheus := fiberprometheus.New(utils.GetAppName())
	prometheus.RegisterAt(s.Server, "/metrics")
	s.Server.Use(prometheus.Middleware)

	// OpenTelemetry Middleware
	if s.FrameworkOptions.OtelEnabled {
		s.Server.Use(otelfiber.Middleware())
	}

	// Gzip Middleware
	s.Server.Use(compress.New())

	// Custom Logging Middleware
	s.Server.Use(slogfiber.New(slog.Default()))

	// Define Routes
	h := common.NewRouteHandlerFactory(s.WebServer)
	s.Server.Get("/", adaptor.HTTPHandler(h.MainRouteHandler()))
	s.Server.Get("/health", adaptor.HTTPHandler(h.HealthRouteHandler()))
	s.Server.Get("/logger", adaptor.HTTPHandler(h.LoggerRouteHandler()))
	s.Server.Get("/framework", adaptor.HTTPHandler(h.SwitchRouteHandler()))

	// Optional Statviz
	if s.FrameworkOptions.StatsvizEnabled {
		mux := http.NewServeMux()

		// Register statsviz handlerson the mux.
		statsviz.Register(mux)

		// Register Statsviz routes on the Fiber app
		s.Server.Use("/debug/statsviz", adaptor.HTTPHandler(mux))
		s.Server.Get("/debug/statsviz/*", adaptor.HTTPHandler(mux))
	}

	slog.DebugContext(ctx, "Starting server", "address", s.FrameworkOptions.ListenAddr)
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
		if err := s.Server.Listener(ln); err != nil {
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

	if err := s.Server.ShutdownWithContext(ctx); err != nil {
		slog.ErrorContext(ctx, "Error stopping web server", "error", err)
	} else {
		slog.InfoContext(ctx, "Web server stopped successfully")
	}

	s.Running = false
}
