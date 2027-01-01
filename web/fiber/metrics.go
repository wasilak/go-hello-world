package fiber

import (
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// metrics replaces fiberprometheus, which has no release for Fiber v3.
// Metric names and labels match what fiberprometheus.New(name) served for v2
// (namespace "http", const label service), so existing dashboards keep working.
type metrics struct {
	registry *prometheus.Registry
	requests *prometheus.CounterVec
	duration *prometheus.HistogramVec
	inFlight *prometheus.GaugeVec

	routesOnce sync.Once
	registered map[string]struct{}
}

// newMetrics builds a fresh registry each time (the default one would panic on a
// second registration after a framework switch) that also carries the Go and
// process collectors, which the other frameworks get from the default registry.
func newMetrics(service string) *metrics {
	constLabels := prometheus.Labels{}
	if service != "" {
		constLabels["service"] = service
	}

	registry := prometheus.NewRegistry()
	registry.MustRegister(collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))

	labels := []string{"status_code", "method", "path"}
	m := &metrics{
		registry: registry,
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name:        "http_requests_total",
			Help:        "Count all http requests by status code, method and path.",
			ConstLabels: constLabels,
		}, labels),
		duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:        "http_request_duration_seconds",
			Help:        "Duration of all HTTP requests by status code, method and path.",
			ConstLabels: constLabels,
			// fiberprometheus went down to 1ns, which no request reaches; start at 100µs.
			Buckets: []float64{0.0001, 0.0005, 0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30, 60},
		}, labels),
		inFlight: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name:        "http_requests_in_progress_total",
			Help:        "All the requests in progress",
			ConstLabels: constLabels,
		}, []string{"method"}),
	}
	registry.MustRegister(m.requests, m.duration, m.inFlight)
	return m
}

// handler serves the registry (Go, process and request metrics).
func (m *metrics) handler() http.Handler {
	return promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{EnableOpenMetrics: true})
}

// middleware counts requests per route template. Requests that match no registered
// route (404 on arbitrary paths) are not recorded, so the path label cannot grow without bound.
func (m *metrics) middleware(c fiber.Ctx) error {
	method := strings.Clone(c.Method())

	m.inFlight.WithLabelValues(method).Inc()
	defer m.inFlight.WithLabelValues(method).Dec()

	start := time.Now()
	err := c.Next()

	route := normalizePath(strings.Clone(c.Route().Path))
	// A catch-all "/" route (app.Use) also matches unknown paths; then the raw path decides.
	if route == "/" {
		route = normalizePath(strings.Clone(c.Path()))
	}

	m.routesOnce.Do(func() {
		m.registered = make(map[string]struct{})
		for _, r := range c.App().GetRoutes(true) {
			m.registered[r.Method+" "+normalizePath(r.Path)] = struct{}{}
		}
	})
	if _, ok := m.registered[method+" "+route]; !ok {
		return err
	}

	status := fiber.StatusInternalServerError
	if err != nil {
		if e, ok := err.(*fiber.Error); ok {
			status = e.Code
		}
	} else {
		status = c.Response().StatusCode()
	}

	code := strconv.Itoa(status)
	m.requests.WithLabelValues(code, method, route).Inc()
	m.duration.WithLabelValues(code, method, route).Observe(time.Since(start).Seconds())
	return err
}

func normalizePath(p string) string {
	if p = strings.TrimRight(p, "/"); p == "" {
		return "/"
	}
	return p
}
