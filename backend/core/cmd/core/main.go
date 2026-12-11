// Core is the service for sellers (the future website): the HTTP API and the
// storage of the survey and the orders. The bot works through the same API.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/T1mC0de/bot_constructor/backend/core/internal/api"
	"github.com/T1mC0de/bot_constructor/backend/core/internal/storage/postgres"
)

func main() {
	if err := run(); err != nil {
		slog.Error("core stopped with error", "err", err)
		os.Exit(1)
	}
}

func run() error {
	addr := getenv("HTTP_ADDR", "localhost:8080")
	if len(os.Args) > 2 || (len(os.Args) == 2 && os.Args[1] != "import-json") {
		return errors.New("usage: core [import-json]")
	}
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return errors.New("DATABASE_URL is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	store, err := postgres.Open(ctx, dsn)
	cancel()
	if err != nil {
		return err
	}
	defer store.Close()

	if len(os.Args) == 2 {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		return importJSON(ctx, store)
	}

	server := &http.Server{
		Addr:              addr,
		Handler:           api.NewHandler(store),
		ReadHeaderTimeout: 10 * time.Second,
	}

	// On Ctrl+C or SIGTERM stop accepting requests and let the current ones finish.
	signalCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	shutdownDone := make(chan error, 1)
	go func() {
		<-signalCtx.Done()
		slog.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		shutdownDone <- server.Shutdown(shutdownCtx)
	}()

	slog.Info("core started", "addr", addr)
	if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return <-shutdownDone
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
