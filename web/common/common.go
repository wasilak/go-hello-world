package common

import (
	"context"
	"crypto/subtle"
	"errors"
	"github.com/wasilak/cachego"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	loggergoLib "github.com/wasilak/loggergo/lib"
	"go.opentelemetry.io/otel/trace"
)

// HealthResponse type
type HealthResponse struct {
	Status string `json:"status"`
}

// LoggerResponse type
type LoggerResponse struct {
	LogLevelCurrent  string `json:"log_level_current"`
	LogLevelPrevious string `json:"log_level_previous"`
}

// FrameworkResponse type
type FrameworkResponse struct {
	FrameworkCurrent  string `json:"framework_current"`
	FrameworkPrevious string `json:"framework_previous"`
}

// ErrorResponse is the JSON body of a rejected request.
type ErrorResponse struct {
	Error   string   `json:"error"`
	Allowed []string `json:"allowed,omitempty"`
}

// ValidFrameworks lists the names accepted by the -web-framework flag and /framework.
// Package web fills it from its server registry (common cannot import web).
var ValidFrameworks []string

// ErrUnknownFramework is returned for a name that is not in ValidFrameworks.
var ErrUnknownFramework = errors.New("unknown framework")

// IsValidFramework reports whether name is one of ValidFrameworks.
func IsValidFramework(name string) bool {
	return slices.Contains(ValidFrameworks, name)
}

// UnknownFrameworkResponse is the body sent with HTTP 400 for an unknown name.
func UnknownFrameworkResponse() ErrorResponse {
	return ErrorResponse{Error: ErrUnknownFramework.Error(), Allowed: ValidFrameworks}
}

// AdminStatus checks the Authorization header of a state-changing route.
// It returns 0 when the request may proceed (no token configured, or token matches),
// 401 when the header is missing and 403 when it does not match.
func (w *WebServer) AdminStatus(authorization string) int {
	token := w.FrameworkOptions.AdminToken
	if token == "" {
		return 0
	}
	if authorization == "" {
		return http.StatusUnauthorized
	}
	given, ok := strings.CutPrefix(authorization, "Bearer ")
	if !ok || subtle.ConstantTimeCompare([]byte(given), []byte(token)) != 1 {
		return http.StatusForbidden
	}
	return 0
}

// APIResponseRequest type
type APIResponseRequest struct {
	Host       string      `json:"host"`
	RemoteAddr string      `json:"remote_addr"`
	RequestURI string      `json:"request_uri"`
	Method     string      `json:"method"`
	Proto      string      `json:"proto"`
	UserAgent  string      `json:"user_agent"`
	URL        *url.URL    `json:"url"`
	Headers    http.Header `json:"headers"`
}

// APIResponse type
type APIResponse struct {
	Host      string             `json:"host"`
	Framework string             `json:"framework"`
	Request   APIResponseRequest `json:"request"`
}

type FrameworkOptions struct {
	ListenAddr      string
	OtelEnabled     bool
	StatsvizEnabled bool
	Tracer          trace.Tracer
	LogLevelConfig  *slog.LevelVar
	TraceProvider   trace.TracerProvider
	AdminToken      string // empty = disabled

	// Cache enables the /cache demo route when set. The caller owns it and closes it.
	Cache cachego.CacheInterface

	// AppCtx is cancelled when the application shuts down. It may be nil.
	AppCtx context.Context
	// ShutdownTimeout bounds every Stop. Zero means 10s.
	ShutdownTimeout time.Duration
	// ReadHeaderTimeout limits how long a client may take to send request headers. Zero means 10s.
	ReadHeaderTimeout time.Duration
}

type WebServer struct {
	MU               sync.Mutex
	Running          bool
	Framework        string
	FrameworkOptions FrameworkOptions
}

type WebServerInterface interface {
	// Start binds the listen address and serves in the background.
	// It returns an error when the address cannot be bound.
	Start(ctx context.Context) error
	Stop(ctx context.Context)
	// Addr returns the bound address (useful with port 0), empty before Start succeeded.
	Addr() string
}

// Create a channel to signal framework changes
var (
	FrameworkChannel chan string
)

func (w *WebServer) SetMainResponse(ctx context.Context, r *http.Request) APIResponse {
	_, span := w.FrameworkOptions.Tracer.Start(ctx, "response")
	hostname, _ := os.Hostname()
	response := APIResponse{
		Host:      hostname,
		Framework: w.Framework,
		Request: APIResponseRequest{
			Host:       r.Host,
			URL:        r.URL,
			RemoteAddr: r.RemoteAddr,
			RequestURI: r.RequestURI,
			Method:     r.Method,
			Proto:      r.Proto,
			UserAgent:  r.UserAgent(),
			Headers:    withoutCredentials(r.Header),
		},
	}
	span.End()
	return response
}

// sensitiveHeaders must never be echoed back by the root handler.
var sensitiveHeaders = []string{"Authorization", "Cookie", "Proxy-Authorization", "Set-Cookie"}

// withoutCredentials returns a copy of h without credential headers.
func withoutCredentials(h http.Header) http.Header {
	clean := h.Clone()
	for _, name := range sensitiveHeaders {
		clean.Del(name)
	}
	return clean
}

// DefaultReadHeaderTimeout is used when FrameworkOptions.ReadHeaderTimeout is zero.
const DefaultReadHeaderTimeout = 10 * time.Second

// IdleTimeout closes idle keep-alive connections. WriteTimeout is not set on purpose:
// statsviz streams over a WebSocket.
const IdleTimeout = 120 * time.Second

// ReadHeaderTimeoutOrDefault returns the configured read-header timeout or the default.
func (o FrameworkOptions) ReadHeaderTimeoutOrDefault() time.Duration {
	if o.ReadHeaderTimeout <= 0 {
		return DefaultReadHeaderTimeout
	}
	return o.ReadHeaderTimeout
}

func (w *WebServer) SetLogLevelResponse(ctx context.Context, current string) LoggerResponse {
	ctx, span := w.FrameworkOptions.Tracer.Start(ctx, "logLevelResponse")

	response := LoggerResponse{
		LogLevelCurrent: w.FrameworkOptions.LogLevelConfig.Level().String(),
	}

	newLogLevel := loggergoLib.LogLevelFromString(current)

	w.FrameworkOptions.LogLevelConfig.Set(newLogLevel)

	response.LogLevelPrevious = w.FrameworkOptions.LogLevelConfig.Level().String()

	slog.DebugContext(ctx, "log_level_changed", "from", response.LogLevelPrevious, "to", response.LogLevelCurrent)

	span.End()

	return response
}

func (w *WebServer) SetFrameworkResponse(ctx context.Context, current string) (FrameworkResponse, error) {
	ctx, span := w.FrameworkOptions.Tracer.Start(ctx, "FrameworkResponse")
	defer span.End()

	if !IsValidFramework(current) {
		slog.WarnContext(ctx, "framework_rejected", "name", current)
		return FrameworkResponse{FrameworkPrevious: w.Framework}, ErrUnknownFramework
	}

	response := FrameworkResponse{
		FrameworkPrevious: w.Framework,
	}

	if w.Framework != current {
		var appDone <-chan struct{}
		if w.FrameworkOptions.AppCtx != nil {
			appDone = w.FrameworkOptions.AppCtx.Done()
		}
		// Do not block forever when the application is shutting down and RunWebServer no longer reads.
		select {
		case FrameworkChannel <- current:
		case <-appDone:
		case <-ctx.Done():
		}
	}

	response.FrameworkCurrent = current

	outcome := "framework_not_changed"
	if response.FrameworkPrevious != response.FrameworkCurrent {
		outcome = "framework_changed"
	}
	slog.DebugContext(ctx, outcome, "from", response.FrameworkPrevious, "to", response.FrameworkCurrent)

	return response, nil
}
