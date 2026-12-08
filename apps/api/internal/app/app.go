// Package app assembles dependencies and owns the application lifecycle.
package app

import (
	"course3/apps/api/internal/training"
	trainingpg "course3/apps/api/internal/training/postgres"

	"context"
	"course3/apps/api/internal/ai"
	"course3/apps/api/internal/ai/gigachat"
	aipg "course3/apps/api/internal/ai/postgres"
	"course3/apps/api/internal/auth"
	authpg "course3/apps/api/internal/auth/postgres"
	"course3/apps/api/internal/availability"
	availabilitypg "course3/apps/api/internal/availability/postgres"
	calendarpg "course3/apps/api/internal/calendar/postgres"
	"course3/apps/api/internal/documents"
	"course3/apps/api/internal/documents/local"
	"course3/apps/api/internal/documents/poppler"
	docpg "course3/apps/api/internal/documents/postgres"
	"course3/apps/api/internal/pet"
	petpg "course3/apps/api/internal/pet/postgres"
	plannerpg "course3/apps/api/internal/planner/postgres"
	"course3/apps/api/internal/tasks"
	taskpg "course3/apps/api/internal/tasks/postgres"
	"crypto/tls"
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

	files, err := local.New(cfg.FilesDir)
	if err != nil {
		return err
	}
	defer files.Close()
	taskRepo := taskpg.New(pool)
	var provider ai.Provider
	if cfg.GigaKey != "" {
		provider = gigachat.New(cfg.GigaKey, cfg.GigaScope, cfg.GigaModel)
	}
	handler := httpapi.New(health.New(pool, cfg.DBTimeout), logger, spec, httpapi.Options{
		Calendar:      calendarpg.Repository{DB: pool},
		Planner:       plannerpg.Repository{DB: pool},
		Reviews:       aipg.New(pool),
		AI:            ai.New(aipg.New(pool), provider, cfg.GigaModel),
		Pet:           pet.New(petpg.Repository{DB: pool}),
		Work:          tasks.NewWorkService(taskRepo),
		Availability:  availability.New(availabilitypg.New(pool)),
		LocalPortOnly: cfg.LocalPortOnly,
		Tasks:         tasks.New(taskRepo),
		Identity:      auth.New(authpg.New(pool), cfg.SessionTTL),
		Text:          documents.NewTextService(docpg.New(pool), files, poppler.New()),
		Documents:     documents.New(docpg.New(pool), files, cfg.MaxUploadBytes),
		WebOrigin:     cfg.WebOrigin, MaxUploadBytes: cfg.MaxUploadBytes, RequestTimeout: cfg.RequestTimeout,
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
	if cfg.TLSCert != "" {
		cert, e := tls.LoadX509KeyPair(cfg.TLSCert, cfg.TLSKey)
		if e != nil {
			listener.Close()
			return errors.New("TLS configuration unavailable")
		}
		listener = tls.NewListener(listener, &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{cert}})
	}
	trainingCtx, stopTraining := context.WithCancel(ctx)
	trainingDone := make(chan struct{})
	go func() {
		defer close(trainingDone)
		training.Run(trainingCtx, trainingpg.Repository{DB: pool}, cfg.DBTimeout, logger)
	}()
	defer func() {
		stopTraining()
		<-trainingDone
	}()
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
