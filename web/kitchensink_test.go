package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"runtime/pprof"
	"testing"
	"time"

	"github.com/wasilak/cachego"
	cachecfg "github.com/wasilak/cachego/config"
	"github.com/wasilak/go-hello-world/utils"
	"github.com/wasilak/go-hello-world/web/common"
	"github.com/wasilak/profilego"
	profilecfg "github.com/wasilak/profilego/config"
	"github.com/wasilak/profilego/core"
	"go.opentelemetry.io/otel"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

// Every framework serves the shared handlers, so otelgo's http.server.request.duration
// is recorded for all five with the route template of the shared route.
func TestOTelRequestDurationOnEveryFramework(t *testing.T) {
	for _, framework := range testFrameworks {
		t.Run(framework, func(t *testing.T) {
			reader := sdkmetric.NewManualReader()
			previous := otel.GetMeterProvider()
			otel.SetMeterProvider(sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)))
			t.Cleanup(func() { otel.SetMeterProvider(previous) })

			baseURL, _ := startTestServer(t, framework)
			if status, _, _ := get(t, baseURL+"/health", ""); status != http.StatusOK {
				t.Fatalf("/health = %d", status)
			}

			var rm metricdata.ResourceMetrics
			if err := reader.Collect(t.Context(), &rm); err != nil {
				t.Fatal(err)
			}

			found := false
			for _, sm := range rm.ScopeMetrics {
				for _, m := range sm.Metrics {
					if m.Name != "http.server.request.duration" {
						continue
					}
					for _, dp := range m.Data.(metricdata.Histogram[float64]).DataPoints {
						route, _ := dp.Attributes.Value("http.route")
						status, _ := dp.Attributes.Value("http.response.status_code")
						if route.AsString() == "/health" && status.AsInt64() == 200 {
							found = true
						}
					}
				}
			}
			if !found {
				t.Error("http.server.request.duration lacks route=/health status=200")
			}
		})
	}
}

// With a Pyroscope profiler running, a shared handler runs inside the route label.
func TestInstrumentTagsTheProfile(t *testing.T) {
	stub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }))
	defer stub.Close()

	if _, err := profilego.InitWithConfig(t.Context(), profilecfg.Config{
		ApplicationName: utils.GetAppName(),
		ServerAddress:   stub.URL,
		Backend:         core.PyroscopeBackend,
		InitialState:    core.ProfilingEnabled,
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(t.Context()), 5*time.Second)
		defer cancel()
		_ = profilego.Stop(ctx)
	})

	var label string
	h := common.NewRouteHandlerFactory(&common.WebServer{}).Instrument("/probe", http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		label, _ = pprof.Label(r.Context(), "route")
	}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/probe?id=1", nil))

	if label != "/probe" {
		t.Errorf("route label = %q, want the template /probe and not the URL", label)
	}
}

type cacheReply struct {
	Value    string `json:"value"`
	LoadedAt string `json:"loaded_at"`
}

// /cache exists only when a cache is configured, and it loads once (every reply carries the same loaded_at).
func TestCacheRouteIsOptional(t *testing.T) {
	for _, framework := range testFrameworks {
		t.Run(framework+"/disabled", func(t *testing.T) {
			baseURL, _ := startTestServer(t, framework)
			if status, _, _ := get(t, baseURL+"/cache", ""); status != http.StatusNotFound {
				t.Errorf("/cache without a cache = %d, want 404", status)
			}
		})

		t.Run(framework+"/enabled", func(t *testing.T) {
			cache, err := cachego.New(t.Context(), cachecfg.Config{Type: "memory", Expiration: "1m"})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = cache.Close() })

			baseURL, _ := startTestServer(t, framework, func(o *common.FrameworkOptions) { o.Cache = cache })

			seen := map[string]bool{}
			for range 3 {
				status, _, body := get(t, baseURL+"/cache", "")
				if status != http.StatusOK {
					t.Fatalf("/cache = %d", status)
				}
				var reply cacheReply
				if err := json.Unmarshal(body, &reply); err != nil {
					t.Fatal(err)
				}
				seen[reply.LoadedAt] = true
			}

			if len(seen) != 1 {
				t.Errorf("3 requests gave %d different loaded_at values, want 1 (the rest came from the cache)", len(seen))
			}
		})
	}
}
