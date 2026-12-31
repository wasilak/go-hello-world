package common

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/wasilak/cachego"
	"github.com/wasilak/go-hello-world/utils"
	"github.com/wasilak/otelgo/httpmetrics"
	"github.com/wasilak/profilego"
)

// RouteHandlerFactory provides framework-agnostic route handler patterns
type RouteHandlerFactory struct {
	WebServer *WebServer
}

// NewRouteHandlerFactory creates a new factory instance
func NewRouteHandlerFactory(ws *WebServer) *RouteHandlerFactory {
	return &RouteHandlerFactory{
		WebServer: ws,
	}
}

// MainRouteHandler serves "/".
func (f *RouteHandlerFactory) MainRouteHandler() http.HandlerFunc {
	return f.instrumented("/", func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		f.send(ctx, w, r, f.WebServer.SetMainResponse(ctx, r), http.StatusOK)
	})
}

// HealthRouteHandler serves "/health".
func (f *RouteHandlerFactory) HealthRouteHandler() http.HandlerFunc {
	return f.instrumented("/health", func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		slog.DebugContext(ctx, "healthHandler called")
		f.send(ctx, w, r, HealthResponse{Status: "ok"}, http.StatusOK)
	})
}

// LoggerRouteHandler serves "/logger?level=<level>".
func (f *RouteHandlerFactory) LoggerRouteHandler() http.HandlerFunc {
	return f.instrumented("/logger", func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		if !f.authorized(ctx, w, r) {
			return
		}
		f.send(ctx, w, r, f.WebServer.SetLogLevelResponse(ctx, r.URL.Query().Get("level")), http.StatusOK)
	})
}

// SwitchRouteHandler serves "/framework?name=<framework>".
func (f *RouteHandlerFactory) SwitchRouteHandler() http.HandlerFunc {
	return f.instrumented("/framework", func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		if !f.authorized(ctx, w, r) {
			return
		}
		response, err := f.WebServer.SetFrameworkResponse(ctx, r.URL.Query().Get("name"))
		if err != nil {
			f.send(ctx, w, r, UnknownFrameworkResponse(), http.StatusBadRequest)
			return
		}
		f.send(ctx, w, r, response, http.StatusOK)
	})
}

// Instrument wraps a handler registered under a fixed route template. It records otelgo's
// http.server.request.duration and tags the profile samples with the route (profilego).
// The template is fixed per route, never the URL, so the number of series stays bounded.
// Both are no-ops until an OTel meter provider or a profiler is set up.
//
// Wrapping the shared handlers once covers all five frameworks. The framework-specific
// adapters, which also see unmatched requests, are in the otelgo and profilego docs.
func (f *RouteHandlerFactory) Instrument(route string, h http.Handler) http.Handler {
	fixed := func(*http.Request) string { return route }
	return httpmetrics.Middleware(fixed)(profilego.HTTPMiddleware(fixed)(h))
}

func (f *RouteHandlerFactory) instrumented(route string, h http.HandlerFunc) http.HandlerFunc {
	return f.Instrument(route, h).ServeHTTP
}

// cacheEntry is what /cache stores. loaded_at stays the same while the entry is cached.
type cacheEntry struct {
	Value    string `json:"value"`
	LoadedAt string `json:"loaded_at"`
}

// CacheRouteHandler serves "/cache". Register it only when FrameworkOptions.Cache is set.
// It shows cachego's Typed GetOrLoad: the first request loads the value, the next ones read it
// from the cache until it expires (see the cachego.requests metric for hits and misses).
func (f *RouteHandlerFactory) CacheRouteHandler() http.HandlerFunc {
	entries := cachego.NewTyped[cacheEntry](f.WebServer.FrameworkOptions.Cache)

	return f.instrumented("/cache", func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()

		entry, err := entries.GetOrLoad(ctx, "demo", func(context.Context) (cacheEntry, error) {
			host, err := os.Hostname()
			if err != nil {
				return cacheEntry{}, err
			}
			return cacheEntry{Value: host, LoadedAt: time.Now().UTC().Format(time.RFC3339Nano)}, nil
		})
		if err != nil {
			utils.WrapError(err, utils.RuntimeError, "cache lookup failed").LogError(ctx)
			f.send(ctx, w, r, ErrorResponse{Error: http.StatusText(http.StatusInternalServerError)}, http.StatusInternalServerError)
			return
		}

		f.send(ctx, w, r, entry, http.StatusOK)
	})
}

// authorized answers 401 or 403 and returns false when the admin token check fails.
func (f *RouteHandlerFactory) authorized(ctx context.Context, w http.ResponseWriter, r *http.Request) bool {
	status := f.WebServer.AdminStatus(r.Header.Get("Authorization"))
	if status == 0 {
		return true
	}
	f.send(ctx, w, r, ErrorResponse{Error: http.StatusText(status)}, status)
	return false
}

// send writes a JSON response and logs a failure with the request path.
func (f *RouteHandlerFactory) send(ctx context.Context, w http.ResponseWriter, r *http.Request, data any, status int) {
	if err := sendJSONResponse(ctx, w, data, status); err != nil {
		appErr := utils.WrapError(err, utils.RuntimeError, "failed to send JSON response")
		appErr.AddContext("path", r.URL.Path)
		appErr.LogError(ctx)
	}
}

// sendJSONResponse encodes before writing, so an encoding error can still become a 500.
func sendJSONResponse(ctx context.Context, w http.ResponseWriter, data any, statusCode int) error {
	body, err := json.Marshal(data)
	if err != nil {
		slog.ErrorContext(ctx, "Error encoding JSON response", "error", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return err
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	_, err = w.Write(append(body, '\n'))
	return err
}
