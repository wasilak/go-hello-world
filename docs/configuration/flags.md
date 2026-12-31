# Configuration Flags

This document provides a comprehensive reference for all command-line flags available in the go-hello-world application.

## Available Flags

#### Cache demo

The `/cache` route exists only when a cache is configured. It shows [cachego](https://github.com/wasilak/cachego): the first request loads a value, the next ones read it from the cache until it expires. The reply is `{"value":"<hostname>","loaded_at":"<time>"}`, and `loaded_at` stays the same while the entry is cached.

#### `--cache-type`
- **Type**: String
- **Default**: empty (the route is off)
- **Description**: cachego backend: `memory`, `file`, `redis` or `valkey`
- **Example**: `--cache-type=memory`

#### `--cache-address`
- **Type**: String
- **Default**: `127.0.0.1:6379`
- **Description**: Redis or Valkey address, used with `--cache-type=redis` or `valkey`

#### `--cache-ttl`
- **Type**: Duration string
- **Default**: `1m`
- **Description**: How long `/cache` keeps its value

## Server Configuration

#### `--listen-addr`
- **Type**: String
- **Default**: `127.0.0.1:3000`
- **Description**: Server listen address
- **Example**: `--listen-addr=0.0.0.0:8080`

### Logging Configuration

#### `--log-level`
- **Type**: String
- **Default**: `INFO`
- **Description**: Log level (options: DEBUG, INFO, WARN, ERROR)
- **Example**: `--log-level=DEBUG`

#### `--log-format`
- **Type**: String
- **Default**: `text`
- **Description**: Log format (options: text, json, plain)
- **Example**: `--log-format=json`

#### `--dev-flavor`
- **Type**: String
- **Default**: `tint`
- **Description**: Development flavor for logging (options: tint, log/slog)
- **Example**: `--dev-flavor=log/slog`

#### `--output-type`
- **Type**: String
- **Default**: `console`
- **Description**: Output type for logging (options: console, file, fanout)
- **Example**: `--output-type=file`

#### `--log-redact-keys`
- **Type**: String (comma separated)
- **Default**: `authorization,cookie,set-cookie,proxy-authorization,password,token,api_key`
- **Description**: Log attribute keys whose values are replaced with `[REDACTED]` (loggergo `RedactKeys`). Keys match without regard to case, at any depth. Message text and error strings are not scanned. An empty value turns it off.
- **Example**: `--log-redact-keys=authorization,session`

### Observability Configuration

#### `--otel-enabled`
- **Type**: Boolean
- **Default**: `false`
- **Description**: Enable OpenTelemetry traces
- **Example**: `--otel-enabled=true`

#### `--otel-host-metrics`
- **Type**: Boolean
- **Default**: `false`
- **Description**: Enable OpenTelemetry host metrics
- **Example**: `--otel-host-metrics=true`

#### `--otel-runtime-metrics`
- **Type**: Boolean
- **Default**: `false`
- **Description**: Enable OpenTelemetry runtime metrics
- **Example**: `--otel-runtime-metrics=true`

### Performance and Profiling

#### `--statsviz-enabled`
- **Type**: Boolean
- **Default**: `false`
- **Description**: Enable statsviz for visualization
- **Example**: `--statsviz-enabled=true`

#### `--profiling-enabled`
- **Type**: Boolean
- **Default**: `false`
- **Description**: Enable profiling
- **Example**: `--profiling-enabled=true`

#### `--profiling-address`
- **Type**: String
- **Default**: `127.0.0.1:4040`
- **Description**: Profiling server address
- **Example**: `--profiling-address=0.0.0.0:4040`

### Server Timeouts and Shutdown

#### `--shutdown-timeout`
- **Type**: Duration
- **Default**: `10s`
- **Description**: Time allowed for graceful shutdown. On SIGINT or SIGTERM the application stops accepting connections and waits for requests in flight. Then it flushes spans, stops the profiler and closes the logger. All steps share this limit.
- **Example**: `--shutdown-timeout=30s`

#### `--read-header-timeout`
- **Type**: Duration
- **Default**: `10s`
- **Description**: Time a client may take to send the request headers. A slower client is disconnected (protection against Slowloris). Idle keep-alive connections close after 120 seconds. No write timeout is set because statsviz uses a WebSocket. Fiber has no separate header timeout, so the value limits the whole request read.
- **Example**: `--read-header-timeout=5s`

### Access Control

#### `--admin-token`
- **Type**: String
- **Default**: empty (disabled)
- **Description**: Bearer token required on the routes that change state: `/logger` and `/framework`. A request without an `Authorization` header gets `401`. A request with a wrong token or scheme gets `403`. The routes `/`, `/health` and `/metrics` stay open.
- **Example**: `--admin-token=s3cret`, then `curl -H "Authorization: Bearer s3cret" "http://host:3000/logger?level=debug"`
- **Note**: A command-line value is visible in the process list. Use a secret manager or the container spec to pass it.

### Framework Configuration

#### `--web-framework`
- **Type**: String
- **Default**: `gorilla`
- **Description**: Web framework to use (options: gorilla, echo, gin, chi, fiber)
- **Example**: `--web-framework=echo`

## Usage Examples

### Basic Usage
```bash
go run main.go
```

### With Custom Address and Debug Logging
```bash
go run main.go --listen-addr=0.0.0.0:8080 --log-level=DEBUG
```

### With OpenTelemetry and Profiling
```bash
go run main.go --otel-enabled=true --profiling-enabled=true --profiling-address=0.0.0.0:4040
```

### With Different Web Framework
```bash
go run main.go --web-framework=gin
```

## Validation Rules

- `--listen-addr` must be a valid host:port combination
- `--log-level` values are case-insensitive and validated against supported levels
- `--log-format` must be one of the supported formats
- `--profiling-address` must be a valid host:port combination
- `--web-framework` must be one of the supported web frameworks. An unknown value prints the allowed names to stderr and exits with code 2 before anything starts.
- `--shutdown-timeout` and `--read-header-timeout` use Go duration syntax (`500ms`, `10s`, `2m`)
- If the listen address is busy, the application logs the error and exits with code 1

## State-changing GET routes

`GET /logger?level=<level>` and `GET /framework?name=<framework>` change the state of the running process. This is kept for backward compatibility. A browser prefetch, a crawler or a link in a page can trigger them. Without `--admin-token` anyone who can reach the port can change the log level or switch the framework.

- Run the service on a private network, or set `--admin-token`.
- `GET /framework?name=<unknown>` returns `400` with `{"error":"unknown framework","allowed":[...]}`. The process keeps running.
