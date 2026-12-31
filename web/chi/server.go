package chi

import (
	"context"
	"log/slog"
	"net/http"
	"strings"

	"github.com/arl/statsviz"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/riandyrn/otelchi"
	slogchi "github.com/samber/slog-chi"
	"github.com/wasilak/go-hello-world/utils"
	"github.com/wasilak/go-hello-world/web/common"
)

type Server struct {
	runner common.HTTPRunner
	*common.WebServer
}

func (s *Server) handler() http.Handler {

	r := chi.NewRouter()

	// Register Go runtime metrics only if not already registered
	goCollector := collectors.NewGoCollector()
	processCollector := collectors.NewProcessCollector(collectors.ProcessCollectorOpts{})

	// Use shared utility to prevent duplicate registration
	common.RegisterCollectorIfNotRegistered(goCollector)
	common.RegisterCollectorIfNotRegistered(processCollector)

	r.Use(common.DefaultHTTPMetrics().Middleware(func(r *http.Request) string {
		if rc := chi.RouteContext(r.Context()); rc != nil {
			return rc.RoutePattern()
		}
		return ""
	}))

	// OpenTelemetry Middleware
	if s.FrameworkOptions.OtelEnabled {
		r.Use(otelchi.Middleware(utils.GetAppName(), otelchi.WithFilter(func(r *http.Request) bool {
			return !strings.Contains(r.URL.Path, "public/dist") && !strings.Contains(r.URL.Path, "health")
		})))
	}

	// Gzip Middleware
	r.Use(middleware.NewCompressor(5).Handler)

	// Custom Logging Middleware
	r.Use(slogchi.New(slog.Default()))

	// Define Routes
	h := common.NewRouteHandlerFactory(s.WebServer)
	r.Get("/", h.MainRouteHandler())
	r.Get("/health", h.HealthRouteHandler())
	r.Get("/logger", h.LoggerRouteHandler())
	r.Get("/framework", h.SwitchRouteHandler())
	r.Handle("/metrics", promhttp.Handler())

	// Optional Statviz
	if s.FrameworkOptions.StatsvizEnabled {
		// Create statsviz server.
		srv, _ := statsviz.NewServer()

		r.Get("/debug/statsviz/ws", srv.Ws())
		r.Get("/debug/statsviz", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/debug/statsviz/", http.StatusMovedPermanently)
		})
		r.Handle("/debug/statsviz/*", srv.Index())
	}

	return r
}

// Start binds the listen address and serves in the background.
func (s *Server) Start(ctx context.Context) error {
	return s.runner.Start(ctx, s.WebServer, s.handler)
}

// Stop gracefully stops the web server.
func (s *Server) Stop(ctx context.Context) {
	s.runner.Stop(ctx, s.WebServer)
}

// Addr returns the bound address, empty before Start succeeded.
func (s *Server) Addr() string {
	return s.runner.Addr(s.WebServer)
}
