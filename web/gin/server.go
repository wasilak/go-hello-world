package gin

import (
	"context"
	"log/slog"
	"net/http"
	"strings"

	"github.com/arl/statsviz"
	"github.com/gin-contrib/gzip"
	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus/collectors"
	sloggin "github.com/samber/slog-gin"
	"github.com/wasilak/go-hello-world/utils"
	"github.com/wasilak/go-hello-world/web/common"
	ginprometheus "github.com/zsais/go-gin-prometheus"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"
)

type Server struct {
	runner common.HTTPRunner
	*common.WebServer
}

var p *ginprometheus.Prometheus

type slogWriter struct{}

func (sw slogWriter) Write(p []byte) (n int, err error) {
	slog.Default().Info(string(p))
	return len(p), nil
}

func (s *Server) handler() http.Handler {
	gin.DefaultWriter = slogWriter{}

	// Register Go runtime metrics only if not already registered
	goCollector := collectors.NewGoCollector()
	processCollector := collectors.NewProcessCollector(collectors.ProcessCollectorOpts{})

	// Use shared utility to prevent duplicate registration
	common.RegisterCollectorIfNotRegistered(goCollector)
	common.RegisterCollectorIfNotRegistered(processCollector)

	// Create a Gin router
	r := gin.Default()

	// Prometheus Middleware
	if p == nil {
		p = ginprometheus.NewPrometheus(strings.ReplaceAll(utils.GetAppName(), "-", "_"))
	}
	p.Use(r)

	// OpenTelemetry Middleware
	if s.FrameworkOptions.OtelEnabled {
		r.Use(otelgin.Middleware(utils.GetAppName(), otelgin.WithTracerProvider(s.FrameworkOptions.TraceProvider)))
	}

	// Gzip Middleware
	r.Use(gzip.Gzip(gzip.DefaultCompression))

	// Custom Logging Middleware
	r.Use(sloggin.New(slog.Default()))
	r.Use(gin.Recovery())

	// Debug Mode
	if strings.EqualFold(s.FrameworkOptions.LogLevelConfig.Level().String(), "debug") {
		gin.SetMode(gin.DebugMode)
	}

	// Define Routes
	h := common.NewRouteHandlerFactory(s.WebServer)
	r.GET("/", gin.WrapF(h.MainRouteHandler()))
	r.GET("/health", gin.WrapF(h.HealthRouteHandler()))
	r.GET("/logger", gin.WrapF(h.LoggerRouteHandler()))
	r.GET("/framework", gin.WrapF(h.SwitchRouteHandler()))
	// r.GET("/metrics", gin.WrapH(promhttp.Handler()))

	// Optional Statviz
	if s.FrameworkOptions.StatsvizEnabled {
		// Create statsviz server.
		srv, _ := statsviz.NewServer()

		// Specific route for WebSocket
		r.GET("/debug/statsviz/ws", gin.WrapF(srv.Ws()))

		// Static route for the index
		r.GET("/debug/statsviz", func(c *gin.Context) {
			c.Redirect(http.StatusMovedPermanently, "/debug/statsviz/")
		})

		// Define more specific routes for statsviz
		r.GET("/debug/statsviz/plots", gin.WrapH(srv.Index()))
		r.GET("/debug/statsviz/metrics", gin.WrapH(srv.Index()))
		// Add other specific paths as needed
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
