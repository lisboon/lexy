package main

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lisboon/lexy/gen/lexy/matchmaking/v1/matchmakingv1connect"
	"github.com/lisboon/lexy/internal/matchmaking/application"
	"github.com/lisboon/lexy/internal/platform/httpservertest"
	"github.com/lisboon/lexy/internal/platform/postgrestest"
)

func TestServiceRequiresATokenAndAnswersWaitsWhenItStops(t *testing.T) {
	if writeTimeout <= application.MaxWait {
		t.Fatalf("writeTimeout = %v, want more than %v", writeTimeout, application.MaxWait)
	}
	_, err := postgrestest.Run("../../internal/matchmaking/postgres/migrations", func(pool *pgxpool.Pool) int {
		token, address := strings.Repeat("a", 32), httpservertest.FreeAddress(t)
		t.Setenv("LEXY_DATABASE_URL", pool.Config().ConnString())
		t.Setenv("LEXY_SERVICE_TOKENS", token)
		t.Setenv("LEXY_QUEUE_FILES", examples+"duel.yaml")
		t.Setenv("LEXY_ADDRESS", address)
		ctx, stop := context.WithCancel(t.Context())
		defer stop()
		stopped := make(chan error, 1)
		go func() { stopped <- run(ctx, slog.New(slog.DiscardHandler)) }()
		httpservertest.WaitUntilHealthy(t, address)
		create, get := "http://"+address+matchmakingv1connect.MatchmakingServiceCreateTicketProcedure, "http://"+address+matchmakingv1connect.MatchmakingServiceGetTicketProcedure
		ticket := `{"ticketId":"1","queue":"duel","playerIds":["a"],"signals":{"skill":1500}}`

		if status, answer := httpservertest.Post(t, create, "", ticket); status != http.StatusUnauthorized {
			t.Errorf("without a token = %d %s, want %d", status, answer, http.StatusUnauthorized)
		}
		if status, answer := httpservertest.Post(t, create, token, ticket); status != http.StatusOK {
			t.Fatalf("create = %d %s, want %d", status, answer, http.StatusOK)
		}
		time.AfterFunc(300*time.Millisecond, stop)
		if status, answer := httpservertest.Post(t, get, token, `{"ticketId":"1","waitSeconds":30}`); status != http.StatusOK || !strings.Contains(answer, "WAITING") {
			t.Errorf("wait = %d %s, want a waiting ticket", status, answer)
		}

		if err := <-stopped; err != nil {
			t.Errorf("run: %v", err)
		}
		return 0
	})
	if err != nil {
		t.Fatalf("postgres: %v", err)
	}
}

func TestSlowTasksAreLogged(t *testing.T) {
	for took, want := range map[time.Duration]bool{slowTask: false, slowTask + time.Millisecond: true} {
		synctest.Test(t, func(t *testing.T) {
			ctx, stop := context.WithCancel(t.Context())
			var logs bytes.Buffer

			repeat(ctx, slog.New(slog.NewTextHandler(&logs, nil)), "form matches", time.Second, func(context.Context) error {
				time.Sleep(took)
				stop()
				return nil
			})

			if got := strings.Contains(logs.String(), "form matches was slow"); got != want {
				t.Errorf("task of %v logged = %v, want %v: %s", took, got, want, logs.String())
			}
		})
	}
}
