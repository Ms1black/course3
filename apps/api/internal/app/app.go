// Package app assembles dependencies and owns the application lifecycle.
package app

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"time"

	"course3/apps/api/internal/config"
	"course3/apps/api/internal/health"
	"course3/apps/api/internal/platform/postgres"
	"course3/apps/api/internal/transport/httpapi"
)

func Run(ctx context.Context, cfg config.Config, logger *slog.Logger) error {
	spec, err := os.ReadFile(cfg.OpenAPIPath)
	if err != nil {
		return errors.New("OpenAPI contract unavailable")
	}
	pool, err := postgres.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	handler := httpapi.New(health.New(pool, cfg.DBTimeout), logger, spec, httpapi.Options{
		LocalPortOnly: cfg.LocalPortOnly,
	})
	server := &http.Server{
		Addr: cfg.HTTPAddr, Handler: handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", cfg.HTTPAddr)
	if err != nil {
		return errors.New("HTTP listener unavailable")
	}
	logger.Info("HTTP server started", "address", listener.Addr().String())
	return serve(ctx, server, listener, cfg.ShutdownTimeout)
}

func serve(ctx context.Context, server *http.Server, listener net.Listener, timeout time.Duration) error {
	defer listener.Close()
	defer server.Close()
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()

	select {
	case err := <-done:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return errors.New("HTTP server failed")
		}
		return nil
	case <-ctx.Done():
		// Shutdown must outlive the canceled application context.
		shutdown, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			_ = server.Close()
			<-done
			return errors.New("HTTP shutdown deadline exceeded; connections closed")
		}
		<-done
		return nil
	}
}
