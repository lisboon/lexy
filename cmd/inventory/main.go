package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lisboon/lexy/internal/auth"
	"github.com/lisboon/lexy/internal/inventory/application"
	"github.com/lisboon/lexy/internal/inventory/postgres"
	"github.com/lisboon/lexy/internal/inventory/rpc"
)

const (
	readHeaderTimeout = 5 * time.Second
	readTimeout       = 10 * time.Second
	writeTimeout      = 20 * time.Second
	idleTimeout       = 2 * time.Minute
	shutdownTimeout   = 20 * time.Second
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("inventory stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	tokens, err := auth.NewServiceTokens(strings.Split(os.Getenv("LEXY_SERVICE_TOKENS"), ","))
	if err != nil {
		return fmt.Errorf("read LEXY_SERVICE_TOKENS: %w", err)
	}
	pool, err := openDatabase(ctx, os.Getenv("LEXY_DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()

	mux := http.NewServeMux()
	repository := postgres.NewRepository(pool)
	handler := rpc.NewHandler(
		application.NewApplyTransactionsHandler(repository),
		application.NewGetInventoryHandler(repository),
		logger,
	)
	mux.Handle("/", tokens.Require(handler))
	mux.HandleFunc("GET /healthz", func(http.ResponseWriter, *http.Request) {})

	return serve(ctx, logger, newServer(cmp.Or(os.Getenv("LEXY_ADDRESS"), ":8080"), mux))
}

func openDatabase(ctx context.Context, url string) (*pgxpool.Pool, error) {
	if url == "" {
		return nil, errors.New("LEXY_DATABASE_URL is required")
	}
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("read LEXY_DATABASE_URL: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("connect to the database: %w", err)
	}
	return pool, nil
}

func newServer(address string, handler http.Handler) *http.Server {
	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	protocols.SetUnencryptedHTTP2(true)
	return &http.Server{
		Addr:              address,
		Handler:           handler,
		Protocols:         protocols,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}
}

func serve(ctx context.Context, logger *slog.Logger, server *http.Server) error {
	failed := make(chan error, 1)
	go func() { failed <- server.ListenAndServe() }()
	logger.Info("inventory started", "address", server.Addr)

	select {
	case err := <-failed:
		return fmt.Errorf("listen: %w", err)
	case <-ctx.Done():
	}

	logger.Info("inventory stopping")
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	return server.Shutdown(shutdownCtx)
}
