package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"sea_battle/market/api"
	"sea_battle/market/internal/auth"
	"sea_battle/market/internal/repository"

	"github.com/joho/godotenv"
)

func main() {
	if err := run(); err != nil {
		slog.Error("market service stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("load .env: %w", err)
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	adminAuth, err := auth.NewAdminMiddleware(
		os.Getenv("JWT_SECRET"),
		os.Getenv("MARKET_ADMIN_USERS"),
	)
	if err != nil {
		return fmt.Errorf("configure administrator authentication: %w", err)
	}
	userAuth, err := auth.NewUserMiddleware(os.Getenv("JWT_SECRET"))
	if err != nil {
		return fmt.Errorf("configure user authentication: %w", err)
	}

	repo, err := repository.NewRepository(logger)
	if err != nil {
		return fmt.Errorf("initialize market repository: %w", err)
	}
	defer repo.Close()

	address := os.Getenv("MARKET_ADDRESS")
	if address == "" {
		address = "0.0.0.0:28080"
	}

	server := &http.Server{
		Addr:              address,
		Handler:           api.NewHandler(repo, userAuth, adminAuth, logger),
		ReadHeaderTimeout: 5 * time.Second,
	}

	serverErrors := make(chan error, 1)
	go func() {
		logger.Info("market service listening", "address", address)
		serverErrors <- server.ListenAndServe()
	}()

	shutdownSignal, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	select {
	case err := <-serverErrors:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("serve market: %w", err)
	case <-shutdownSignal.Done():
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			return fmt.Errorf("shutdown market server: %w", err)
		}
		return nil
	}
}
