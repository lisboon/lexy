package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/lisboon/lexy/internal/auth"
	"github.com/lisboon/lexy/internal/inventory/application"
	inventorypostgres "github.com/lisboon/lexy/internal/inventory/postgres"
	"github.com/lisboon/lexy/internal/inventory/rpc"
	"github.com/lisboon/lexy/internal/platform/background"
	"github.com/lisboon/lexy/internal/platform/httpserver"
	"github.com/lisboon/lexy/internal/platform/postgres"
	"github.com/lisboon/lexy/internal/platform/retention"
)

const (
	writeTimeout  = 20 * time.Second
	cleanInterval = time.Minute
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, logger)
	stop()
	if err != nil {
		logger.Error("inventory stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, logger *slog.Logger) error {
	tokens, err := auth.NewServiceTokens(strings.Split(os.Getenv("LEXY_SERVICE_TOKENS"), ","))
	if err != nil {
		return fmt.Errorf("read LEXY_SERVICE_TOKENS: %w", err)
	}
	databaseURL := os.Getenv("LEXY_DATABASE_URL")
	if databaseURL == "" {
		return errors.New("LEXY_DATABASE_URL is required")
	}
	pool, err := postgres.Open(ctx, databaseURL)
	if err != nil {
		return fmt.Errorf("open the database: %w", err)
	}
	defer pool.Close()

	repository := inventorypostgres.NewRepository(pool)
	go background.Repeat(ctx, logger, "delete old transactions", cleanInterval, retention.Clean(repository.DeleteTransactions, time.Now))

	handler := rpc.NewHandler(
		application.NewApplyTransactionsHandler(repository),
		application.NewGetInventoryHandler(repository),
		logger,
	)
	server := httpserver.New(cmp.Or(os.Getenv("LEXY_ADDRESS"), ":8080"), writeTimeout, tokens.Require(logger, handler))
	return httpserver.Serve(ctx, logger, server)
}
