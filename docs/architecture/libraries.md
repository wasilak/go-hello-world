# Libraries in use

go-hello-world doubles as the showcase for the libraries it uses. Each row shows where to look.

| Library | What it does here | Where | Docs |
| --- | --- | --- | --- |
| [loggergo](https://github.com/wasilak/loggergo) | Logger setup, log level changes at runtime, secret redaction (`--log-redact-keys`) | `main.go` | [FRAMEWORKS](https://github.com/wasilak/loggergo/blob/main/docs/FRAMEWORKS.md), [MODES](https://github.com/wasilak/loggergo/blob/main/docs/MODES.md) |
| [otelgo](https://github.com/wasilak/otelgo) | Trace and meter providers, request duration metric (`httpmetrics`) | `main.go`, `web/common/handlers.go` | [FRAMEWORKS](https://github.com/wasilak/otelgo/blob/main/docs/FRAMEWORKS.md) |
| [profilego](https://github.com/wasilak/profilego) | Pyroscope profiling, per-route profile tags (`HTTPMiddleware`) | `main.go`, `web/common/handlers.go` | [FRAMEWORKS](https://github.com/wasilak/profilego/blob/main/docs/FRAMEWORKS.md) |
| [cachego](https://github.com/wasilak/cachego) | The optional `/cache` route (`Typed`, `GetOrLoad`, hit and miss metric) | `kitchensink.go`, `web/common/handlers.go` | [README](https://github.com/wasilak/cachego#typed-values-and-getorload) |

## One place for all five frameworks

The app serves the same routes on gorilla, echo, gin, chi and fiber. The route handlers are shared `net/http` handlers (`RouteHandlerFactory`). `Instrument` wraps each of them once with the otelgo and profilego middleware, so all five frameworks get both without per-framework code.

That wrapping sees only requests that reach a handler. For a middleware that also sees unmatched requests, use the per-framework adapters in the otelgo and profilego docs. Both pages have snippets for all five frameworks, checked to compile.

## Not in this app

- Tracing middleware per framework (`otelmux`, `echo-opentelemetry`, `otelgin`, `otelchi`, `gofiber/contrib/v3/otel`) is used. It lives in each `web/<framework>/server.go`.
- Pyroscope runs only with `--profiling-enabled`. The route tags do nothing without it.
