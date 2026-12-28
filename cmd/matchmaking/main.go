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

	"github.com/VictoriaMetrics/metrics"

	"github.com/lisboon/lexy/internal/auth"
	"github.com/lisboon/lexy/internal/matchmaking/application"
	"github.com/lisboon/lexy/internal/matchmaking/events"
	"github.com/lisboon/lexy/internal/matchmaking/monitoring"
	matchmakingpostgres "github.com/lisboon/lexy/internal/matchmaking/postgres"
	"github.com/lisboon/lexy/internal/matchmaking/rpc"
	"github.com/lisboon/lexy/internal/platform/background"
	"github.com/lisboon/lexy/internal/platform/httpserver"
	platformmonitoring "github.com/lisboon/lexy/internal/platform/monitoring"
	"github.com/lisboon/lexy/internal/platform/postgres"
	"github.com/lisboon/lexy/internal/platform/retention"
)

const (
	writeTimeout  = application.MaxWait + 20*time.Second
	formInterval  = time.Second
	checkInterval = 250 * time.Millisecond
	openInterval  = 500 * time.Millisecond
	closeInterval = 5 * time.Second
	findInterval  = 10 * time.Second
	sendInterval  = 500 * time.Millisecond
	cleanInterval = time.Minute

	matchesPerBatch = 10
	ticketsPerBatch = 1000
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
	databaseURL, natsURL := os.Getenv("LEXY_DATABASE_URL"), os.Getenv("LEXY_NATS_URL")
	if databaseURL == "" {
		return errors.New("LEXY_DATABASE_URL is required")
	}
	pool, err := postgres.Open(ctx, databaseURL, os.Getenv("LEXY_DATABASE_MAX_CONNECTIONS"))
	if err != nil {
		return fmt.Errorf("open the database: %w", err)
	}
	defer pool.Close()

	set := metrics.NewSet()
	platformmonitoring.CountConnections(set, pool)
	repository, tasks := matchmakingpostgres.NewRepository(pool, natsURL != ""), background.NewTasks(logger, set)
	storage := monitoring.WatchStorage(repository, set, time.Now)
	watcher := application.NewTicketWatcher(repository, time.Now)
	formMatches := application.NewFormMatchesHandler(storage, time.Now)
	go tasks.Repeat(ctx, "check followed tickets", checkInterval, watcher.Check)
	for name, queue := range queues {
		monitoring.ShowLifetime(set, queue)
		go tasks.Repeat(ctx, "form matches of "+string(name), formInterval, func(ctx context.Context) error {
			_, err := formMatches.Handle(ctx, queue)
			return err
		})
	}

	for region, cluster := range clusters {
		openSessions := application.NewOpenSessionsHandler(storage, monitoring.WatchOpener(cluster, set, region), time.Now)
		closeSessions := application.NewCloseSessionsHandler(storage, cluster, time.Now)
		findLostMatches := application.NewFindLostMatchesHandler(storage, cluster, time.Now)
		go tasks.Repeat(ctx, fmt.Sprintf("open sessions in region %q", region), openInterval, func(ctx context.Context) error {
			return openSessions.Handle(ctx, region)
		})
		go tasks.Repeat(ctx, fmt.Sprintf("close sessions in region %q", region), closeInterval, func(ctx context.Context) error {
			return closeSessions.Handle(ctx, region)
		})
		go tasks.Repeat(ctx, fmt.Sprintf("find lost matches in region %q", region), findInterval, func(ctx context.Context) error {
			return findLostMatches.Handle(ctx, region)
		})
	}

	if natsURL != "" {
		publisher, err := events.NewPublisher(natsURL, logger)
		if err != nil {
			return fmt.Errorf("read LEXY_NATS_URL: %w", err)
		}
		defer publisher.Close()
		go tasks.Repeat(ctx, "send match events", sendInterval, application.NewSendEventsHandler(repository, publisher).Handle)
	}

	go tasks.Repeat(ctx, "delete old matches", cleanInterval, retention.Clean(repository.DeleteMatches, matchesPerBatch, time.Now))
	go tasks.Repeat(ctx, "delete old tickets", cleanInterval, retention.Clean(repository.DeleteUnmatchedTickets, ticketsPerBatch, time.Now))

	handler := rpc.NewHandler(
		application.NewCreateTicketHandler(queues, repository, time.Now),
		application.NewGetTicketHandler(repository, watcher, time.Now),
		application.NewCancelTicketHandler(repository, time.Now),
		application.NewFinishMatchHandler(repository, time.Now),
		logger,
		platformmonitoring.CountRequests(set),
	)
	server := httpserver.New(cmp.Or(os.Getenv("LEXY_ADDRESS"), ":8080"), writeTimeout, tokens.Require(logger, handler))
	server.RegisterOnShutdown(watcher.Stop)
	metricsServer := httpserver.New(cmp.Or(os.Getenv("LEXY_METRICS_ADDRESS"), ":9090"), writeTimeout, platformmonitoring.NewHandler(set))
	return httpserver.Serve(ctx, logger, server, metricsServer)
}
