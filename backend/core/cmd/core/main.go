// Core is the service for sellers (the future website): the HTTP API and the
// storage of the survey and the orders. The bot works through the same API.
package main

import (
	"context"
	"encoding/base64"
	"errors"
	"github.com/T1mC0de/bot_constructor/backend/core/internal/cabinet"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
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

	var cabinetReady bool
	if err := store.DB().QueryRowContext(context.Background(), "SELECT to_regclass('cabinet_users') IS NOT NULL AND to_regclass('cabinet_updates') IS NOT NULL").Scan(&cabinetReady); err != nil {
		return err
	}
	if !cabinetReady {
		return errors.New("cabinet schema is missing; apply all core migrations")
	}
	key, err := base64.StdEncoding.DecodeString(os.Getenv("TOKEN_ENCRYPTION_KEY"))
	if err != nil {
		return errors.New("TOKEN_ENCRYPTION_KEY must be base64")
	}
	service := cabinet.New(store.DB(), cabinet.Config{
		CabinetURL:        os.Getenv("CABINET_URL"),
		TelegramTransport: os.Getenv("TELEGRAM_TRANSPORT"),
		ManagerToken:      os.Getenv("TELEGRAM_MANAGER_TOKEN"), ManagerUsername: os.Getenv("TELEGRAM_MANAGER_USERNAME"),
		ManagerSecret: os.Getenv("TELEGRAM_MANAGER_SECRET"), PublicURL: os.Getenv("PUBLIC_URL"), EncryptionKey: key,
		SMTPAddress: os.Getenv("SMTP_ADDRESS"), SMTPUsername: os.Getenv("SMTP_USERNAME"),
		SMTPPassword: os.Getenv("SMTP_PASSWORD"), SMTPFrom: os.Getenv("SMTP_FROM"),
	})
	v2 := service.Handler()
	legacy := api.NewHandler(store)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/v2/") {
			v2.ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/v1/") {
			host, _, _ := net.SplitHostPort(r.RemoteAddr)
			ip := net.ParseIP(host)
			if os.Getenv("PUBLIC_URL") != "" || ip == nil || !ip.IsLoopback() {
				http.Error(w, "legacy API is loopback-only", http.StatusForbidden)
				return
			}
		}
		legacy.ServeHTTP(w, r)
	})
	server := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	// On Ctrl+C or SIGTERM stop accepting requests and let the current ones finish.
	signalCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	pollingDone := make(chan struct{})
	go func() { defer close(pollingDone); service.RunPolling(signalCtx) }()
	notificationsDone := make(chan struct{})
	go func() { defer close(notificationsDone); service.RunNotifications(signalCtx) }()
	defer func() { stop(); <-pollingDone; <-notificationsDone }()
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
