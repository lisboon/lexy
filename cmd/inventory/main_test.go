package main

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lisboon/lexy/gen/lexy/inventory/v1/inventoryv1connect"
	"github.com/lisboon/lexy/internal/platform/httpservertest"
	"github.com/lisboon/lexy/internal/platform/postgrestest"
)

func TestServiceRequiresAToken(t *testing.T) {
	_, err := postgrestest.Run("../../internal/inventory/postgres/migrations", func(pool *pgxpool.Pool) int {
		token, address, metricsAddress := strings.Repeat("a", 32), httpservertest.FreeAddress(t), httpservertest.FreeAddress(t)
		t.Setenv("LEXY_DATABASE_URL", pool.Config().ConnString())
		t.Setenv("LEXY_SERVICE_TOKENS", token)
		t.Setenv("LEXY_ADDRESS", address)
		t.Setenv("LEXY_METRICS_ADDRESS", metricsAddress)
		t.Setenv("LEXY_DATABASE_MAX_CONNECTIONS", "7")
		ctx, stop := context.WithCancel(t.Context())
		defer stop()
		stopped := make(chan error, 1)
		go func() { stopped <- run(ctx, slog.New(slog.DiscardHandler)) }()
		httpservertest.WaitUntilHealthy(t, address)

		for sent, want := range map[string]int{"": http.StatusUnauthorized, token: http.StatusOK} {
			status, body := httpservertest.Post(t, "http://"+address+inventoryv1connect.InventoryServiceGetInventoryProcedure, sent, `{"playerId":"a"}`)
			if status != want {
				t.Errorf("token %q = %d %s, want %d", sent, status, body, want)
			}
		}

		httpservertest.AssertMetrics(t, metricsAddress,
			`lexy_requests_total{method="GetInventory",code="ok"} 1`,
			`lexy_task_runs_total{task="delete old transactions"}`,
			"lexy_database_connections_max 7\n",
		)

		stop()
		if err := <-stopped; err != nil {
			t.Errorf("run: %v", err)
		}
		return 0
	})
	if err != nil {
		t.Fatalf("postgres: %v", err)
	}
}
