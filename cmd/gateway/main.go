// Command gateway runs the go-llm-gateway HTTP server.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/mohittambi/go-llm-gateway/internal/config"
	"github.com/mohittambi/go-llm-gateway/internal/server"
	"github.com/mohittambi/go-llm-gateway/internal/version"
)

// maxLoadBalancerDrainDelay is the upper limit on the time spent telling load
// balancers that the instance is leaving, before active connections are closed.
const maxLoadBalancerDrainDelay = 2 * time.Second

func main() {
	// os.Exit skips deferred functions, so all cleanup happens inside run first.
	if err := run(); err != nil {
		// Each error is logged once, here, at the point where the process gives up.
		startupLogger := newLogger(os.Stderr, slog.LevelError)
		startupLogger.Error("gateway stopped", "error", err.Error())
		os.Exit(1)
	}
}

// run wires the gateway together and blocks until it stops.
func run() error {
	// Step 1: fail before opening a port if any setting is invalid.
	configuration, err := config.Load()
	if err != nil {
		return err
	}

	// Step 2: create one logger and pass it to every component.
	logger := newLogger(os.Stdout, configuration.LogLevel)

	// Step 3: SIGINT comes from Ctrl+C; SIGTERM comes from Docker and Kubernetes.
	shutdownContext, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()

	// Step 4: bind the port synchronously so that a port conflict is reported
	// before the process claims to be ready.
	var listenConfig net.ListenConfig
	listener, err := listenConfig.Listen(shutdownContext, "tcp", configuration.ListenAddr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", configuration.ListenAddr, err)
	}

	gatewayServer := server.New(configuration, logger)
	gatewayServer.MarkReady()

	// Buffer the channel so the serving goroutine can exit even if run has
	// already moved on to shutdown and is no longer reading it.
	serveErrors := make(chan error, 1)
	go func() {
		serveErrors <- gatewayServer.HTTP.Serve(listener)
	}()

	logger.Info("gateway started", "listen_addr", listener.Addr().String(), "version", version.Version)

	select {
	case serveErr := <-serveErrors:
		gatewayServer.MarkDraining()
		if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			return fmt.Errorf("serve http: %w", serveErr)
		}
		return nil
	case <-shutdownContext.Done():
	}

	// Restore default signal handling: a second Ctrl+C now terminates the
	// process immediately instead of waiting for the grace period.
	stopSignals()
	logger.Info("shutdown started", "grace_period", configuration.ShutdownGracePeriod.String())

	shutdownErr := stopGracefully(gatewayServer, configuration.ShutdownGracePeriod)

	// Shutdown and Close both cause Serve to return, so this receive cannot
	// block forever and ensures the serving goroutine has finished.
	serveErr := <-serveErrors
	if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
		shutdownErr = errors.Join(shutdownErr, fmt.Errorf("serve http: %w", serveErr))
	}
	if shutdownErr != nil {
		return shutdownErr
	}

	logger.Info("gateway stopped cleanly")
	return nil
}

// newLogger writes JSON logs to the given output stream.
func newLogger(output io.Writer, level slog.Level) *slog.Logger {
	handler := slog.NewJSONHandler(output, &slog.HandlerOptions{Level: level})
	return slog.New(handler)
}

// stopGracefully marks the server unavailable, drains active requests, and
// closes any connections that remain when the grace period expires.
func stopGracefully(gatewayServer *server.Server, shutdownGracePeriod time.Duration) error {
	// One deadline covers the whole shutdown, so the pre-drain wait cannot
	// push the process past the time its orchestrator allows.
	ctx, cancel := context.WithTimeout(context.Background(), shutdownGracePeriod)
	defer cancel()

	gatewayServer.MarkDraining()

	// Keep serving briefly so that in-flight load-balancer probes see the
	// failed readiness check. Use at most a quarter of a short grace period.
	drainDelay := maxLoadBalancerDrainDelay
	if quarterGracePeriod := shutdownGracePeriod / 4; quarterGracePeriod < drainDelay {
		drainDelay = quarterGracePeriod
	}
	drainTimer := time.NewTimer(drainDelay)
	defer drainTimer.Stop()
	select {
	case <-drainTimer.C:
	case <-ctx.Done():
	}

	if err := gatewayServer.HTTP.Shutdown(ctx); err != nil {
		// Force remaining connections closed rather than leaving the process hung.
		closeErr := gatewayServer.HTTP.Close()
		return errors.Join(fmt.Errorf("drain http requests within %s: %w", shutdownGracePeriod, err), closeErr)
	}
	return nil
}
