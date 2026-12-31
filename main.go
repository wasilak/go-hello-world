package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"log/slog"

	otelgometrics "github.com/wasilak/otelgo/metrics"
	otelgotracer "github.com/wasilak/otelgo/tracing"
	"go.opentelemetry.io/otel"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/trace"

	"github.com/wasilak/go-hello-world/utils"
	"github.com/wasilak/go-hello-world/web"
	"github.com/wasilak/go-hello-world/web/common"
	"github.com/wasilak/loggergo"
	"github.com/wasilak/profilego"
	"github.com/wasilak/profilego/config"
	"github.com/wasilak/profilego/core"
)

func main() {
	// Cancelled on SIGINT or SIGTERM
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	listenAddr := flag.String("listen-addr", "127.0.0.1:3000", "server listen address")
	logLevel := flag.String("log-level", slog.LevelInfo.String(), fmt.Sprintf("log level %s", loggergo.Types.AllLogLevels()))
	logFormat := flag.String("log-format", loggergo.Types.LogFormatText.String(), fmt.Sprintf("log format %s", loggergo.Types.AllLogFormats()))
	otelEnabled := flag.Bool("otel-enabled", false, "OpenTelemetry traces enabled")
	otelHostMetricsEnabled := flag.Bool("otel-host-metrics", false, "OpenTelemetry host metrics enabled")
	otelRuntimeMetricsEnabled := flag.Bool("otel-runtime-metrics", false, "OpenTelemetry runtime metrics enabled")
	statsvizEnabled := flag.Bool("statsviz-enabled", false, "statsviz enabled")
	profilingEnabled := flag.Bool("profiling-enabled", false, "Profiling enabled")
	profilingAddress := flag.String("profiling-address", "http://localhost:4040", "Profiling address")
	webFramework := flag.String("web-framework", "gorilla", "Web framework (gorilla, echo, gin, chi, fiber)")
	devFlavor := flag.String("dev-flavor", loggergo.Types.DevFlavorTint.String(), fmt.Sprintf("Dev flavor %s", loggergo.Types.AllDevFlavors()))
	outPutType := flag.String("output-type", loggergo.Types.OutputConsole.String(), fmt.Sprintf("Output type %s", loggergo.Types.AllOutputTypes()))
	shutdownTimeout := flag.Duration("shutdown-timeout", 10*time.Second, "time allowed for graceful shutdown")
	readHeaderTimeout := flag.Duration("read-header-timeout", common.DefaultReadHeaderTimeout, "time a client may take to send request headers")
	adminToken := flag.String("admin-token", "", "Bearer token required on /logger and /framework (empty = disabled)")
	logRedactKeys := flag.String("log-redact-keys", defaultRedactKeys, "comma separated log attribute keys whose values are replaced with [REDACTED]")
	cacheType := flag.String("cache-type", "", "enable the /cache demo route with this cachego backend: memory, file, redis, valkey (empty = disabled)")
	cacheAddress := flag.String("cache-address", "127.0.0.1:6379", "Redis or Valkey address for -cache-type")
	cacheTTL := flag.String("cache-ttl", "1m", "how long /cache keeps its value")
	flag.Parse()

	if !common.IsValidFramework(*webFramework) {
		fmt.Fprintf(os.Stderr, "unknown -web-framework %q, allowed: %s\n", *webFramework, strings.Join(common.ValidFrameworks, ", "))
		os.Exit(2)
	}

	if *profilingEnabled {
		profileGoConfig := config.Config{
			ApplicationName: utils.GetAppName(),
			ServerAddress:   *profilingAddress,
			Backend:         core.PyroscopeBackend,
			InitialState:    core.ProfilingEnabled,
		}

		_, err := profilego.InitWithConfig(ctx, profileGoConfig)
		if err != nil {
			slog.ErrorContext(ctx, "Failed to initialize profiling", "error", err)
			os.Exit(1)
		}
	}

	loggerConfig := loggergo.Config{
		Level:        loggergo.Types.LogLevelFromString(*logLevel),
		Format:       loggergo.Types.LogFormatFromString(*logFormat),
		OutputStream: os.Stdout,
		DevMode:      loggergo.Types.LogLevelFromString(*logLevel) == slog.LevelDebug && *logFormat == "plain",
		Output:       loggergo.Types.OutputTypeFromString(*outPutType),
		DevFlavor:    loggergo.Types.DevFlavorFromString(*devFlavor),
		RedactKeys:   redactKeys(*logRedactKeys),
	}

	var tracer = otel.Tracer(utils.GetAppName())
	var traceProvider *trace.TracerProvider
	var meterProvider *sdkmetric.MeterProvider
	var err error

	if *otelEnabled {
		otelGoTracingConfig := otelgotracer.Config{
			HostMetricsEnabled:    *otelHostMetricsEnabled,
			RuntimeMetricsEnabled: *otelRuntimeMetricsEnabled,
		}
		ctx, traceProvider, err = otelgotracer.Init(ctx, otelGoTracingConfig)
		if err != nil {
			slog.ErrorContext(ctx, err.Error())
			os.Exit(1)
		}

		// The meter provider is global: otelgo's http.server.request.duration uses it.
		ctx, meterProvider, err = otelgometrics.Init(ctx, otelgometrics.OtelGoMetricsConfig{})
		if err != nil {
			slog.ErrorContext(ctx, err.Error())
			os.Exit(1)
		}

		loggerConfig.OtelServiceName = utils.GetAppName()
		loggerConfig.Output = loggergo.Types.OutputFanout
		loggerConfig.OtelLoggerName = "github.com/wasilak/go-hello-world"
		loggerConfig.OtelTracingEnabled = true

		otel.SetTracerProvider(traceProvider)
		tracer = traceProvider.Tracer(utils.GetAppName())
	}

	ctx, span := tracer.Start(ctx, "main")

	ctx, _, err = loggergo.Init(ctx, loggerConfig)
	if err != nil {
		slog.ErrorContext(ctx, err.Error())
		os.Exit(1)
	}

	logLevelConfig := loggergo.GetLogLevelAccessor()

	cache, err := newCache(ctx, *cacheType, *cacheAddress, *cacheTTL)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to create the cache", "error", err)
		os.Exit(1)
	}

	slog.DebugContext(ctx, "flags",
		"listen-addr", *listenAddr,
		"log-level", *logLevel,
		"log-format", *logFormat,
		"otel-enabled", *otelEnabled,
		"profiling-enabled", *profilingEnabled,
		"profiling-address", *profilingAddress,
		"web-framework", *webFramework,
		"statsviz-enabled", *statsvizEnabled,
	)

	if strings.EqualFold(logLevelConfig.Level().String(), "debug") {
		slog.DebugContext(ctx, "Debug mode enabled")
	}

	frameworkOptions := common.FrameworkOptions{
		ListenAddr:        *listenAddr,
		OtelEnabled:       *otelEnabled,
		StatsvizEnabled:   *statsvizEnabled,
		Tracer:            tracer,
		LogLevelConfig:    logLevelConfig,
		TraceProvider:     traceProvider,
		AdminToken:        *adminToken,
		ShutdownTimeout:   *shutdownTimeout,
		ReadHeaderTimeout: *readHeaderTimeout,
		Cache:             cache,
	}

	// Create a channel to signal framework changes
	common.FrameworkChannel = make(chan string)

	var webErr error
	webDone := make(chan struct{})
	go func() {
		defer close(webDone)
		webErr = web.RunWebServer(ctx, frameworkOptions)
	}()

	select {
	case common.FrameworkChannel <- *webFramework:
	case <-ctx.Done():
	case <-webDone:
	}

	// Wait for SIGINT or SIGTERM, or for the web server to fail
	select {
	case <-ctx.Done():
	case <-webDone:
	}
	slog.InfoContext(ctx, "Application exiting")

	// RunWebServer stops the web server with its own shutdown context; wait for it.
	<-webDone

	span.End()

	// Order: tracer provider, profiler, logger (the logger last so the others can still log).
	var steps []shutdownStep
	if traceProvider != nil {
		steps = append(steps, shutdownStep{"tracer provider", traceProvider.Shutdown})
	}
	if meterProvider != nil {
		steps = append(steps, shutdownStep{"meter provider", meterProvider.Shutdown})
	}
	if cache != nil {
		steps = append(steps, shutdownStep{"cache", func(context.Context) error { return cache.Close() }})
	}
	if *profilingEnabled {
		steps = append(steps, shutdownStep{"profiler", func(c context.Context) error { return profilego.Stop(c) }})
	}
	steps = append(steps, shutdownStep{"logger", loggergo.ShutdownContext})
	shutdown(ctx, *shutdownTimeout, steps...)

	if webErr != nil {
		stop() // os.Exit skips the deferred stop
		os.Exit(1)
	}
}
