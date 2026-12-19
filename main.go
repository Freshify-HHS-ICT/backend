package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Freshify-HHS-ICT/backend/config"
	"github.com/MonkyMars/gecho"
	"github.com/joho/godotenv"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		os.Exit(1)
	}
}

func run() error {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("load environment: %w", err)
	}

	cfg := config.GetConfig()
	logLevel := gecho.ParseLogLevel(cfg.Server.LogLevel)
	logger := gecho.NewLogger(gecho.NewConfig(
		gecho.WithShowCaller(true),
		gecho.WithLogLevel(logLevel),
	))
	if err := validateAllowedOrigins(cfg.Cors.AllowedOrigins); err != nil {
		return fmt.Errorf("invalid CORS configuration: %w", err)
	}
	limiter, err := newRateLimiter(cfg.RateLimit)
	if err != nil {
		return fmt.Errorf("invalid rate limit configuration: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := connectDatabase(ctx, logger, cfg.Database)
	if err != nil {
		return err
	}
	defer db.Close()

	mux := http.NewServeMux()
	registerProductRoutes(mux, newProductStore(db), logger)
	handler := securityHeaders(corsMiddleware(
		cfg.Cors.AllowedOrigins,
		logger,
		rateLimitMiddleware(limiter, logger, mux),
	))

	server := &http.Server{
		Addr:              cfg.Server.Address,
		Handler:           gecho.Handlers.HandleLogging(handler, logger),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	serverErrors := make(chan error, 1)
	go func() {
		logger.Info("HTTP server listening", gecho.Field("address", cfg.Server.Address))
		serverErrors <- server.ListenAndServe()
	}()

	select {
	case err := <-serverErrors:
		if !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("serve HTTP: %w", err)
		}
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("shut down HTTP server: %w", err)
		}
		if err := <-serverErrors; !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("serve HTTP: %w", err)
		}
	}
	return nil
}
