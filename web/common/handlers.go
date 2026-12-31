package common

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"

	"github.com/wasilak/go-hello-world/utils"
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
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		f.send(ctx, w, r, f.WebServer.SetMainResponse(ctx, r), http.StatusOK)
	}
}

// HealthRouteHandler serves "/health".
func (f *RouteHandlerFactory) HealthRouteHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		slog.DebugContext(ctx, "healthHandler called")
		f.send(ctx, w, r, HealthResponse{Status: "ok"}, http.StatusOK)
	}
}

// LoggerRouteHandler serves "/logger?level=<level>".
func (f *RouteHandlerFactory) LoggerRouteHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		if !f.authorized(ctx, w, r) {
			return
		}
		f.send(ctx, w, r, f.WebServer.SetLogLevelResponse(ctx, r.URL.Query().Get("level")), http.StatusOK)
	}
}

// SwitchRouteHandler serves "/framework?name=<framework>".
func (f *RouteHandlerFactory) SwitchRouteHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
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
	}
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

// GenericErrorHandler provides a standardized error handler
func (f *RouteHandlerFactory) GenericErrorHandler(err error, path string, w http.ResponseWriter) {
	// Use the new standardized error types
	appErr := utils.WrapError(err, utils.RuntimeError, "route handler error")
	appErr.AddContext("path", path)
	appErr.LogError(context.Background()) // Use background context since original may be cancelled

	http.Error(w, "Internal server error", http.StatusInternalServerError)
}

// ValidateRequest is a helper to validate incoming requests
func (f *RouteHandlerFactory) ValidateRequest(r *http.Request, expectedMethod string) *utils.AppError {
	if r.Method != expectedMethod {
		err := utils.NewAppError(
			utils.ValidationError,
			"method not allowed",
			nil,
		)
		err.AddContext("expected", expectedMethod)
		err.AddContext("received", r.Method)
		return err
	}
	return nil
}

// GetHostname returns the current hostname with error handling
func (f *RouteHandlerFactory) GetHostname() (string, *utils.AppError) {
	hostname, err := os.Hostname()
	if err != nil {
		return "", utils.WrapError(err, utils.RuntimeError, "failed to get hostname")
	}
	return hostname, nil
}
