package main

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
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

func TestAMatchGetsAServerAndTheServerIsClosed(t *testing.T) {
	const server = `{"status":{"state":"Allocated","gameServerName":"duos-1","address":"10.0.0.1","ports":[{"port":7152}]}}`
	closed := make(chan string, 1)
	clusters := writeCluster(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			closed <- r.URL.Query().Get("labelSelector")
			return
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, server)
	})
	queue := filepath.Join(t.TempDir(), "queue.yaml")
	if err := os.WriteFile(queue, []byte(`
queue: solo
teams: 1
teamSize: 1
ticketLifetime: 1m
regions: {names: [sa-east], ideal: 80, limit: 160}
fleet: duos
maxDuration: 1h
`), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	_, err := postgrestest.Run("../../internal/matchmaking/postgres/migrations", func(pool *pgxpool.Pool) int {
		token, address := strings.Repeat("a", 32), httpservertest.FreeAddress(t)
		t.Setenv("LEXY_DATABASE_URL", pool.Config().ConnString())
		t.Setenv("LEXY_SERVICE_TOKENS", token)
		t.Setenv("LEXY_QUEUE_FILES", queue)
		t.Setenv("LEXY_CLUSTER_FILE", clusters)
		t.Setenv("LEXY_ADDRESS", address)
		ctx, stop := context.WithCancel(t.Context())
		stopped := make(chan error, 1)
		go func() { stopped <- run(ctx, slog.New(slog.DiscardHandler)) }()
		defer func() {
			stop()
			if err := <-stopped; err != nil {
				t.Errorf("run: %v", err)
			}
		}()
		httpservertest.WaitUntilHealthy(t, address)
		create, get := "http://"+address+matchmakingv1connect.MatchmakingServiceCreateTicketProcedure, "http://"+address+matchmakingv1connect.MatchmakingServiceGetTicketProcedure

		if status, answer := httpservertest.Post(t, create, token, `{"ticketId":"1","queue":"solo","playerIds":["a"],"latenciesMs":{"sa-east":20}}`); status != http.StatusOK {
			t.Fatalf("create = %d %s, want %d", status, answer, http.StatusOK)
		}
		if _, answer := httpservertest.Post(t, get, token, `{"ticketId":"1","waitSeconds":9}`); !strings.Contains(answer, `"address":"10.0.0.1"`) || !strings.Contains(answer, `"port":7152`) {
			t.Fatalf("ticket = %s, want the address of the server", answer)
		}
		if _, err := pool.Exec(t.Context(), "UPDATE matches SET closes_at = now()"); err != nil {
			t.Fatalf("end the match: %v", err)
		}
		select {
		case selector := <-closed:
			if !strings.HasPrefix(selector, "lexy.dev/match=") {
				t.Errorf("closed %q, want the servers of the match", selector)
			}
		case <-time.After(10 * time.Second):
			t.Error("the forgotten server was not closed")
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
