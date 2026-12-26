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
	"github.com/lisboon/lexy/internal/matchmaking/application"
	matchmakingpostgres "github.com/lisboon/lexy/internal/matchmaking/postgres"
	"github.com/lisboon/lexy/internal/matchmaking/rpc"
	"github.com/lisboon/lexy/internal/platform/httpserver"
	"github.com/lisboon/lexy/internal/platform/postgres"
)

const (
	writeTimeout  = application.MaxWait + 20*time.Second
	formInterval  = time.Second
	checkInterval = 250 * time.Millisecond
	openInterval  = 500 * time.Millisecond
	closeInterval = 5 * time.Second
	failureDelay  = time.Second
	slowTask      = 3 * time.Second
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, logger)
	stop()
	if err != nil {
		logger.Error("matchmaking stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, logger *slog.Logger) error {
	tokens, err := auth.NewServiceTokens(strings.Split(os.Getenv("LEXY_SERVICE_TOKENS"), ","))
	if err != nil {
		return fmt.Errorf("read LEXY_SERVICE_TOKENS: %w", err)
	}
	queues, err := readQueues(strings.Split(os.Getenv("LEXY_QUEUE_FILES"), ","))
	if err != nil {
		return fmt.Errorf("read LEXY_QUEUE_FILES: %w", err)
	}
	clusters, err := readClusters(os.Getenv("LEXY_CLUSTER_FILE"), queues)
	if err != nil {
		return fmt.Errorf("read LEXY_CLUSTER_FILE: %w", err)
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

	repository := matchmakingpostgres.NewRepository(pool)
	watcher := application.NewTicketWatcher(repository, time.Now)
	formMatches := application.NewFormMatchesHandler(repository, time.Now)
	go repeat(ctx, logger, "check followed tickets", checkInterval, watcher.Check)
	for name, queue := range queues {
		go repeat(ctx, logger, "form matches of "+string(name), formInterval, func(ctx context.Context) error {
			_, err := formMatches.Handle(ctx, queue)
			return err
		})
	}

	for region, cluster := range clusters {
		openSessions := application.NewOpenSessionsHandler(repository, cluster, time.Now)
		closeSessions := application.NewCloseSessionsHandler(repository, cluster, time.Now)
		go repeat(ctx, logger, fmt.Sprintf("open sessions in region %q", region), openInterval, func(ctx context.Context) error {
			return openSessions.Handle(ctx, region)
		})
		go repeat(ctx, logger, fmt.Sprintf("close sessions in region %q", region), closeInterval, func(ctx context.Context) error {
			return closeSessions.Handle(ctx, region)
		})
	}

	handler := rpc.NewHandler(
		application.NewCreateTicketHandler(queues, repository, time.Now),
		application.NewGetTicketHandler(repository, watcher, time.Now),
		application.NewCancelTicketHandler(repository, time.Now),
		logger,
	)
	server := httpserver.New(cmp.Or(os.Getenv("LEXY_ADDRESS"), ":8080"), writeTimeout, tokens.Require(logger, handler))
	server.RegisterOnShutdown(watcher.Stop)
	return httpserver.Serve(ctx, logger, server)
}

func repeat(ctx context.Context, logger *slog.Logger, name string, interval time.Duration, task func(context.Context) error) {
	for {
		delay, started := interval, time.Now()
		if err := task(ctx); err != nil && ctx.Err() == nil {
			logger.Error(name+" failed", "error", err)
			delay = max(delay, failureDelay)
		}
		if took := time.Since(started); took > slowTask {
			logger.Warn(name+" was slow", "duration_ms", took.Milliseconds())
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}
