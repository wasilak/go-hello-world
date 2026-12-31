package web

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/wasilak/go-hello-world/web/common"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

// RunWebServer starts the framework sent on common.FrameworkChannel and restarts
// it on every switch, until ctx is cancelled. It returns nil after a clean stop
// and an error when a server cannot start (for example the port is in use).
func RunWebServer(ctx context.Context, frameworkOptions common.FrameworkOptions) error {
	caser := cases.Title(language.English)
	frameworkOptions.AppCtx = ctx

	timeout := frameworkOptions.ShutdownTimeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	// The shutdown context must outlive ctx: ctx is already cancelled when we stop on exit.
	stop := func(server common.WebServerInterface) {
		stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), timeout)
		defer cancel()
		server.Stop(stopCtx)
	}
	var server common.WebServerInterface
	var isRunning bool

	for {
		select {
		case <-ctx.Done():
			// Context cancellation received, stop the server and exit
			if isRunning && server != nil {
				slog.DebugContext(ctx, "Shutting down server before exiting")
				stop(server)
			}
			return nil

		case webFramework := <-common.FrameworkChannel:
			if !common.IsValidFramework(webFramework) {
				slog.ErrorContext(ctx, "Ignoring unknown web framework", "type", webFramework, "allowed", common.ValidFrameworks)
				continue
			}

			// Stop the currently running server if one exists
			if isRunning && server != nil {
				slog.DebugContext(ctx, "Stopping server", "type", caser.String(webFramework))
				stop(server)
				isRunning = false
			}

			// Initialize the selected framework
			slog.DebugContext(ctx, "Starting server", "type", caser.String(webFramework))
			slog.DebugContext(ctx, "Features supported", "loggergo", true, "statsviz", true, "tracing", true)

			ws := common.WebServer{
				Framework:        webFramework,
				FrameworkOptions: frameworkOptions,
			}

			server, _ = NewServer(webFramework, &ws) // the name was validated above

			// Start the new server
			if server != nil {
				if err := server.Start(ctx); err != nil {
					slog.ErrorContext(ctx, "Failed to start web server", "type", caser.String(webFramework), "error", err)
					return fmt.Errorf("start %s server: %w", webFramework, err)
				}
				isRunning = true
			}
		}
	}
}
