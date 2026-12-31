# System Architecture Overview

This document provides an architectural overview of the go-hello-world application, including system components, relationships, and observability integration patterns.

## Architecture Diagram

```mermaid
graph TB
    subgraph "Application Layer"
        A[Main Application]
        subgraph "Web Frameworks"
            G(Gorilla)
            E(Echo)
            GI(Gin)
            CH(Chi)
            F(Fiber)
        end
    end

    subgraph "Common Layer"
        CM[Common Interfaces]
        RF[Route Handler Factory]
        WS[Web Server]
    end

    subgraph "Observability Layer"
        L[Loggergo]
        OT[Otelgo]
        P[Profilego]
        PR[Prometheus]
    end

    subgraph "Utilities"
        U[Utils]
        ER[Error Handling]
    end

    A --> G
    A --> E
    A --> GI
    A --> CH
    A --> F
    A --> CM
    A --> U

    G --> CM
    E --> CM
    GI --> CM
    CH --> CM
    F --> CM

    CM --> RF
    CM --> WS

    A --> L
    A --> OT
    A --> P
    G --> PR
    E --> PR
    GI --> PR
    CH --> PR
    F --> PR

    U --> ER
```

## Component Relationships

### Main Application
- **Purpose**: Entry point of the application
- **Responsibilities**:
  - Configuration management
  - Observability setup (logging, tracing, profiling)
  - Framework selection and switching
  - Signal handling for graceful shutdown

### Web Frameworks Layer
The application supports multiple web frameworks through a common abstraction:

- **Gorilla**: Uses gorilla/mux router on the shared net/http runner
- **Echo**: Uses echo framework with middleware approach
- **Gin**: Uses gin framework with recovery and logging middleware, on the shared net/http runner
- **Chi**: Uses chi router on the shared net/http runner
- **Fiber**: Uses fiber framework (Express.js inspired) with fasthttp

### Common Layer
- **Common Interfaces**: Defines shared interfaces across frameworks
- **Route Handler Factory**: One set of `http.HandlerFunc` handlers for `/`, `/health`, `/logger` and `/framework`. Gorilla and chi use them directly. Gin uses `gin.WrapF`, echo uses `echo.WrapHandler` and fiber uses `adaptor.HTTPHandler`.
- **HTTP Runner** (`web/common/httprunner.go`): One `Start`, `Stop` and `Addr` for the servers built on `net/http` (gorilla, chi, gin). `Start` builds the handler, binds the listener and returns the listen error. Echo and fiber keep thin wrappers because they own their servers.
- **Server Registry** (`web/registry.go`): An ordered list of name and factory. It replaces the `switch` in `RunWebServer`. The flag, the `/framework` route and the error messages take the allowed names from it.
- **HTTP Metrics** (`web/common/httpmetrics.go`): One middleware for chi and gorilla.
- **Web Server**: Base server functionality shared across implementations

### Observability Layer
- **Loggergo**: Handles application logging with configurable levels and formats
- **Otelgo**: Provides OpenTelemetry tracing and metrics integration
- **Profilego**: Handles application profiling (with migration to new API)
- **Prometheus**: Provides metrics collection and exposure

## Framework Abstraction Layer

The application uses a web server abstraction pattern:

```
type WebServer struct {
    MU               sync.Mutex
    Running          bool
    Framework        string
    FrameworkOptions FrameworkOptions
}

type FrameworkOptions struct {
    ListenAddr      string
    OtelEnabled     bool
    StatsvizEnabled bool
    Tracer          trace.Tracer
    LogLevelConfig  *slog.LevelVar
    TraceProvider   trace.TracerProvider
    AdminToken      string        // empty = disabled
    AppCtx          context.Context
    ShutdownTimeout time.Duration // zero = 10s
    ReadHeaderTimeout time.Duration // zero = 10s
}

type WebServerInterface interface {
    Start(ctx context.Context) error // binds the address, returns the listen error
    Stop(ctx context.Context)
    Addr() string                    // bound address
}
```

### Common Methods
- `SetMainResponse()`: Creates standardized response for the main endpoint
- `SetLogLevelResponse()`: Handles logging level changes
- `SetFrameworkResponse()`: Handles framework switching
- `AdminStatus()`: Checks the bearer token for `/logger` and `/framework` (0, 401 or 403)
- Route handlers are standardized using the RouteHandlerFactory. `/` drops the `Authorization`, `Cookie`, `Proxy-Authorization` and `Set-Cookie` request headers from its output.

## Shutdown

`main` uses `signal.NotifyContext` for SIGINT and SIGTERM. When the context is cancelled, the steps run in this order, with one deadline (`--shutdown-timeout`) and a context that is detached from the cancelled one:

1. `RunWebServer` stops the active web server and drains requests in flight. `main` waits for it to return.
2. The tracer provider shuts down and flushes spans.
3. The profiler stops.
4. The logger shuts down last, so the other steps can still log.

If a server cannot start (for example the port is in use), `RunWebServer` returns the error and the process exits with code 1. No package under `web/` calls `os.Exit`.

## Observability Integration Patterns

### Logging
- Uses slog with configurable levels and formats
- Integrates with OpenTelemetry when enabled
- Context-aware logging with structured data

### Tracing
- OpenTelemetry integration for distributed tracing
- Each request creates spans for different operations
- Tracer passed through framework options

### Metrics
- Prometheus metrics collection for HTTP requests. Metric names per framework: see [metrics](../usage/metrics.md)
- Framework-specific middleware for request timing and counting
- Runtime metrics added for Go application insights

### Profiling
- Profilego integration for application profiling
- Migrated to new API with proper error handling
- Configurable profiling server address

## Data Flow

1. **Request Entry**: Requests enter through the selected web framework
2. **Common Processing**: Request data processed using common WebServer methods
3. **Response Generation**: Standardized response created using common methods
4. **Observability**: Logging, tracing, and metrics collected throughout
5. **Response Output**: Framework-specific response generation

## Configuration Flow

The application uses both command-line flags and environment variables for configuration:

- **Command-Line Flags**: Primary configuration method
- **Environment Variables**: Fallback and service identification
- **Runtime Configuration**: Framework switching via channel communication. A request for an unknown name is rejected with `400` before it reaches the channel. A send does not block once the application stops.

## Error Handling Architecture

- **Standardized Error Types**: Uses common error categories (config, runtime, framework, validation)
- **Error Wrapping**: Preserves error context with additional information
- **Classification**: Errors are classified and metrics are collected
- **Framework Integration**: Consistent error handling across all frameworks
