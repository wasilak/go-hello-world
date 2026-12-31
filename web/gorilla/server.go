package gorilla

import (
	"context"
	"log/slog"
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
	runner common.HTTPRunner
	*common.WebServer
}

func (s *Server) handler(ctx context.Context) http.Handler {
	router := mux.NewRouter()

	// Prometheus middleware and metrics endpoint
	router.Use(common.DefaultHTTPMetrics().Middleware(routeTemplate))
	router.Path("/metrics").Handler(promhttp.Handler())

	// Application-specific routes
	h := common.NewRouteHandlerFactory(s.WebServer)
	router.HandleFunc("/", h.MainRouteHandler())
	router.HandleFunc("/health", h.HealthRouteHandler())
	router.HandleFunc("/logger", h.LoggerRouteHandler())
	router.HandleFunc("/framework", h.SwitchRouteHandler())
	if s.FrameworkOptions.Cache != nil {
		router.HandleFunc("/cache", h.CacheRouteHandler())
	}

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

	return handler
}

// Start binds the listen address and serves in the background.
func (s *Server) Start(ctx context.Context) error {
	return s.runner.Start(ctx, s.WebServer, func() http.Handler { return s.handler(ctx) })
}

// Stop gracefully stops the web server.
func (s *Server) Stop(ctx context.Context) {
	s.runner.Stop(ctx, s.WebServer)
}

// Addr returns the bound address, empty before Start succeeded.
func (s *Server) Addr() string {
	return s.runner.Addr(s.WebServer)
}
