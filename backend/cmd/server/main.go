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

	"deploycheck/backend/internal/httpapi"
	"deploycheck/backend/internal/store"
	"deploycheck/backend/internal/workflow"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	dataFile := valueOrDefault("DATA_FILE", "../data/runs.json")
	address := valueOrDefault("ADDRESS", ":8080")
	webDir := os.Getenv("WEB_DIR")

	state, err := store.NewFileStore(dataFile)
	if err != nil {
		log.Error("open state store", "error", err)
		os.Exit(1)
	}
	if err := state.MarkInterrupted(time.Now().UTC()); err != nil {
		log.Error("recover interrupted runs", "error", err)
		os.Exit(1)
	}

	service := workflow.NewService(state, log)
	server := &http.Server{
		Addr:              address,
		Handler:           httpapi.New(service, log, webDir),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Info("server listening", "address", address, "data_file", dataFile)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("serve", "error", err)
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		log.Error("shutdown", "error", err)
	}
}

func valueOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
