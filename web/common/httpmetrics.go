package common

import (
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/wasilak/go-hello-world/utils"
)

// HTTPMetrics holds the request counter and duration histogram shared by the
// net/http based servers (chi, gorilla).
type HTTPMetrics struct {
	requests *prometheus.CounterVec
	duration *prometheus.HistogramVec
}

// NewHTTPMetrics registers <namespace>_http_requests_total and
// <namespace>_http_request_duration_seconds on reg.
func NewHTTPMetrics(reg prometheus.Registerer, namespace string) *HTTPMetrics {
	labels := []string{"method", "route", "status"}
	m := &HTTPMetrics{
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: namespace + "_http_requests_total",
			Help: "HTTP requests processed, by method, route template and status code.",
		}, labels),
		duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name: namespace + "_http_request_duration_seconds",
			Help: "HTTP request duration in seconds, by method, route template and status code.",
		}, labels),
	}
	reg.MustRegister(m.requests, m.duration)
	return m
}

var (
	defaultHTTPMetrics     *HTTPMetrics
	defaultHTTPMetricsOnce sync.Once
)

// DefaultHTTPMetrics returns the process-wide instance on the default registry.
// It is created once, so a framework switch back does not register twice.
func DefaultHTTPMetrics() *HTTPMetrics {
	defaultHTTPMetricsOnce.Do(func() {
		defaultHTTPMetrics = NewHTTPMetrics(prometheus.DefaultRegisterer, strings.ReplaceAll(utils.GetAppName(), "-", "_"))
	})
	return defaultHTTPMetrics
}

// Middleware records every request. route returns the route template of the
// request; it is called after the handler ran, when routers know the match.
// An empty template is recorded as "unmatched" to keep label cardinality bounded.
func (m *HTTPMetrics) Middleware(route func(*http.Request) string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(rec, r)

			tmpl := route(r)
			if tmpl == "" {
				tmpl = "unmatched"
			}
			labels := prometheus.Labels{"method": r.Method, "route": tmpl, "status": strconv.Itoa(rec.status)}
			m.requests.With(labels).Inc()
			m.duration.With(labels).Observe(time.Since(start).Seconds())
		})
	}
}

// statusRecorder captures the status code. Unwrap keeps http.ResponseController
// (Hijack, Flush, deadlines) working; Flush keeps the http.Flusher assertion working.
type statusRecorder struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (s *statusRecorder) WriteHeader(code int) {
	if !s.wroteHeader {
		s.status = code
		s.wroteHeader = true
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(b []byte) (int, error) {
	s.wroteHeader = true
	return s.ResponseWriter.Write(b)
}

func (s *statusRecorder) Flush() {
	_ = http.NewResponseController(s.ResponseWriter).Flush()
}

func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }
