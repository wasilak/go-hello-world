package common

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
)

func TestHTTPMetricsRecordsRouteAndStatus(t *testing.T) {
	reg := prometheus.NewRegistry()
	m := NewHTTPMetrics(reg, "app")

	h := m.Middleware(func(r *http.Request) string { return "/items/{id}" })(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/items/42", nil))

	families, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, f := range families {
		for _, metric := range f.GetMetric() {
			labels := map[string]string{}
			for _, l := range metric.GetLabel() {
				labels[l.GetName()] = l.GetValue()
			}
			if labels["method"] == "POST" && labels["route"] == "/items/{id}" && labels["status"] == "418" {
				found[f.GetName()] = true
			}
		}
	}
	for _, name := range []string{"app_http_requests_total", "app_http_request_duration_seconds"} {
		if !found[name] {
			t.Errorf("no %s sample with method=POST route=/items/{id} status=418", name)
		}
	}
}

func TestHTTPMetricsDefaultStatusAndUnmatchedRoute(t *testing.T) {
	reg := prometheus.NewRegistry()
	m := NewHTTPMetrics(reg, "app")

	h := m.Middleware(func(r *http.Request) string { return "" })(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("x")) // implicit 200
	}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/nope", nil))

	families, _ := reg.Gather()
	for _, f := range families {
		if f.GetName() != "app_http_requests_total" {
			continue
		}
		labels := map[string]string{}
		for _, l := range f.GetMetric()[0].GetLabel() {
			labels[l.GetName()] = l.GetValue()
		}
		if labels["status"] != "200" || labels["route"] != "unmatched" {
			t.Errorf("labels = %v, want status=200 route=unmatched", labels)
		}
		return
	}
	t.Fatal("app_http_requests_total not found")
}
