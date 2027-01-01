# Prometheus Metrics

`GET /metrics` serves the default Prometheus registry. `<app>` is the application name with `-` replaced by `_`. The name comes from `OTEL_SERVICE_NAME`, then `APP_NAME`, then `go-hello-world` (so `go_hello_world`).

## Request metrics per framework

| Framework | Metric | Labels |
|-----------|--------|--------|
| gorilla, chi | `<app>_http_requests_total` | `method`, `route`, `status` |
| gorilla, chi | `<app>_http_request_duration_seconds` (histogram) | `method`, `route`, `status` |
| echo | `<app>_requests_total` and related echoprometheus metrics | set by echo-contrib |
| gin | `<app>_requests_total` and related go-gin-prometheus metrics | set by go-gin-prometheus |
| fiber | `http_requests_total`, `http_request_duration_seconds`, `http_requests_in_progress_total` (label `path` = route template) | own middleware, `web/fiber/metrics.go` |

`route` is the route template (for example `/items/{id}`), not the raw path. A request that matches no route is recorded as `unmatched`.

## Renamed metrics

The chi and gorilla metrics changed when `chi-prometheus` was replaced by one shared middleware. Update dashboards and alerts.

| Framework | Old name and labels | New name and labels |
|-----------|---------------------|---------------------|
| chi | `<app>_requests_total{code,method,path}` | `<app>_http_requests_total{method,route,status}` |
| chi | `<app>_request_duration_milliseconds{code,method,path}` | `<app>_http_request_duration_seconds{method,route,status}` (seconds, not milliseconds) |
| gorilla | `<app>_requests_count_total{path,host}` | `<app>_http_requests_total{method,route,status}` |
| gorilla | `<app>_http_duration_seconds{path}` | `<app>_http_request_duration_seconds{method,route,status}` |

## Echo

Echo request metrics were missing from `/metrics` because the middleware used a private registry. They are now on the default registry, for example `<app>_requests_total`.

## Runtime metrics

Go runtime (`go_*`) and process (`process_*`) metrics come from the default registry. They appear on gorilla, echo, gin and chi. Fiber serves its own registry, so it does not expose them.

## OpenTelemetry metrics

With `--otel-enabled`, the app also starts an OpenTelemetry meter provider ([otelgo](https://github.com/wasilak/otelgo)). Every shared route then records:

| Metric | Source | Attributes |
| --- | --- | --- |
| `http.server.request.duration` (seconds) | otelgo `httpmetrics` | `http.request.method`, `http.route` (the route template, such as `/health`), `http.response.status_code` |
| `cachego.requests` | cachego `Typed.GetOrLoad` (only with `--cache-type`) | `result`: `hit` or `miss` |

These come in addition to the Prometheus metrics above. They are recorded around the shared handlers, so they are the same for all five frameworks. A request that matches no route never reaches a handler and is not counted here. The Prometheus middleware of each framework still counts it as `unmatched`.
