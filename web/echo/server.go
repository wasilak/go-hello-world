package echo

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"

	"github.com/arl/statsviz"
	"github.com/labstack/echo-contrib/echoprometheus"
	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
	"github.com/prometheus/client_golang/prometheus/collectors"
	slogecho "github.com/samber/slog-echo"
	"github.com/wasilak/go-hello-world/utils"
	"github.com/wasilak/go-hello-world/web/common"
	"go.opentelemetry.io/contrib/instrumentation/github.com/labstack/echo/otelecho"
)

var (
	promMiddlewareOnce sync.Once
	promMiddleware     echo.MiddlewareFunc
)

type Server struct {
	Server *echo.Echo
	addr   string
	*common.WebServer
}

func (s *Server) setup() {
	s.Server = echo.New()

	s.Server.Server.ReadHeaderTimeout = s.FrameworkOptions.ReadHeaderTimeoutOrDefault()
	s.Server.Server.IdleTimeout = common.IdleTimeout

	s.Server.HideBanner = true
	s.Server.HidePort = true

	s.Server.Debug = strings.EqualFold(s.FrameworkOptions.LogLevelConfig.Level().String(), "debug")

	// Register Go runtime metrics only if not already registered
	goCollector := collectors.NewGoCollector()
	processCollector := collectors.NewProcessCollector(collectors.ProcessCollectorOpts{})

	// Use shared utility to prevent duplicate registration
	common.RegisterCollectorIfNotRegistered(goCollector)
	common.RegisterCollectorIfNotRegistered(processCollector)

	if s.FrameworkOptions.OtelEnabled {
		s.Server.Use(otelecho.Middleware(utils.GetAppName(), otelecho.WithTracerProvider(s.FrameworkOptions.TraceProvider), otelecho.WithSkipper(func(c echo.Context) bool {
			return strings.Contains(c.Path(), "public/dist") || strings.Contains(c.Path(), "health")
		})))
	}

	s.Server.Use(slogecho.New(slog.Default()))

	s.Server.Use(middleware.GzipWithConfig(middleware.GzipConfig{
		Skipper: func(c echo.Context) bool {
			return strings.Contains(c.Path(), "metrics")
		},
	}))

	// Registered once on the default registry, which /metrics gathers from.
	// A second setup (framework switched away and back) would panic on duplicate registration.
	promMiddlewareOnce.Do(func() {
		promMiddleware = echoprometheus.NewMiddlewareWithConfig(echoprometheus.MiddlewareConfig{
			Subsystem: strings.ReplaceAll(utils.GetAppName(), "-", "_"),
		})
	})
	s.Server.Use(promMiddleware)

	s.Server.Use(middleware.Recover())

	h := common.NewRouteHandlerFactory(s.WebServer)
	s.Server.GET("/", echo.WrapHandler(h.MainRouteHandler()))
	s.Server.GET("/health", echo.WrapHandler(h.HealthRouteHandler()))
	s.Server.GET("/logger", echo.WrapHandler(h.LoggerRouteHandler()))
	s.Server.GET("/framework", echo.WrapHandler(h.SwitchRouteHandler()))

	s.Server.GET("/metrics", echoprometheus.NewHandler())

	if s.FrameworkOptions.StatsvizEnabled {
		// Create statsviz server and register the handlers on the router.
		mux := http.NewServeMux()

		// Register statsviz handlerson the mux.
		statsviz.Register(mux)

		// Use echo WrapHandler to wrap statsviz ServeMux as echo HandleFunc
		s.Server.GET("/debug/statsviz/", echo.WrapHandler(mux))
		// Serve static content for statsviz UI
		s.Server.GET("/debug/statsviz/*", echo.WrapHandler(mux))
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

	s.setup()

	ln, err := net.Listen("tcp", s.FrameworkOptions.ListenAddr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", s.FrameworkOptions.ListenAddr, err)
	}
	s.addr = ln.Addr().String()
	s.Server.Listener = ln

	slog.DebugContext(ctx, "Starting server", "address", s.addr)
	go func() {
		if err := s.Server.Start(s.addr); err != nil && !errors.Is(err, http.ErrServerClosed) {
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
