package main

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lisboon/lexy/gen/lexy/matchmaking/v1/matchmakingv1connect"
	"github.com/lisboon/lexy/internal/matchmaking/application"
	"github.com/lisboon/lexy/internal/platform/httpservertest"
	"github.com/lisboon/lexy/internal/platform/natstest"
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
		t.Setenv("LEXY_METRICS_ADDRESS", httpservertest.FreeAddress(t))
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
	closed := make(chan string, 2)
	clusters := writeCluster(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			closed <- r.URL.Query().Get("labelSelector")
			return
		}
		if r.Method == http.MethodGet {
			_, _ = io.WriteString(w, `{"kind":"Table","rows":[{"cells":["duos-2"]}]}`)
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
		token, address, metricsAddress := strings.Repeat("a", 32), httpservertest.FreeAddress(t), httpservertest.FreeAddress(t)
		t.Setenv("LEXY_DATABASE_URL", pool.Config().ConnString())
		t.Setenv("LEXY_SERVICE_TOKENS", token)
		t.Setenv("LEXY_QUEUE_FILES", queue)
		t.Setenv("LEXY_CLUSTER_FILE", clusters)
		t.Setenv("LEXY_NATS_URL", "nats://"+natstest.Start(t))
		t.Setenv("LEXY_ADDRESS", address)
		t.Setenv("LEXY_METRICS_ADDRESS", metricsAddress)
		t.Setenv("LEXY_DATABASE_MAX_CONNECTIONS", "7")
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
		finish := "http://" + address + matchmakingv1connect.MatchmakingServiceFinishMatchProcedure

		if status, answer := httpservertest.Post(t, create, token, `{"ticketId":"1","queue":"solo","playerIds":["a"],"latenciesMs":{"sa-east":20}}`); status != http.StatusOK {
			t.Fatalf("create = %d %s, want %d", status, answer, http.StatusOK)
		}
		if _, answer := httpservertest.Post(t, get, token, `{"ticketId":"1","waitSeconds":9}`); !strings.Contains(answer, `"address":"10.0.0.1"`) || !strings.Contains(answer, `"port":7152`) {
			t.Fatalf("ticket = %s, want the address of the server", answer)
		}
		var match string
		if err := pool.QueryRow(t.Context(), "SELECT id FROM matches").Scan(&match); err != nil {
			t.Fatalf("read the match: %v", err)
		}
		if status, answer := httpservertest.Post(t, finish, token, `{"matchId":"`+match+`","result":{"winner":0}}`); status != http.StatusOK {
			t.Fatalf("finish = %d %s, want %d", status, answer, http.StatusOK)
		}
		httpservertest.AssertMetrics(t, metricsAddress,
			`lexy_requests_total{method="FinishMatch",code="ok"} 1`,
			`lexy_requests_total{method="CreateTicket",code="ok"} 1`,
			`lexy_server_requests_total{region="sa-east",fleet="duos",result="given"} 1`,
			`lexy_matches_total{queue="solo"} 1`,
			`lexy_waiting_tickets{queue="solo"}`,
			`lexy_ticket_lifetime_seconds{queue="solo"} 60`,
			`lexy_task_runs_total{task="form matches of solo"}`,
			`lexy_task_runs_total{task="delete old matches"}`,
			`lexy_task_runs_total{task="delete old tickets"}`,
			`lexy_task_runs_total{task="find lost matches in region \"sa-east\""}`,
			"lexy_database_connections_max 7\n",
		)
		alerts, err := os.ReadFile("../../examples/metrics/alerts.yaml")
		if err != nil {
			t.Fatalf("ReadFile: %v", err)
		}
		httpservertest.AssertMetrics(t, metricsAddress, regexp.MustCompile(`lexy_\w+`).FindAllString(string(alerts), -1)...)
		if status, answer := httpservertest.Post(t, create, token, `{"ticketId":"2","queue":"solo","playerIds":["b"],"latenciesMs":{"sa-east":20}}`); status != http.StatusOK {
			t.Fatalf("create = %d %s, want %d", status, answer, http.StatusOK)
		}
		lost := 0
		for deadline := time.Now().Add(findInterval + 10*time.Second); lost == 0 && time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
			if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM matches WHERE lost_at IS NOT NULL").Scan(&lost); err != nil {
				t.Fatalf("read the matches: %v", err)
			}
		}
		sent := 0
		for deadline := time.Now().Add(10 * time.Second); sent < 4 && time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
			if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM match_events WHERE sent_at IS NOT NULL").Scan(&sent); err != nil {
				t.Fatalf("read the events: %v", err)
			}
		}
		if sent != 4 {
			t.Errorf("sent = %d events, want 4: two formed, one finished and one lost", sent)
		}
		httpservertest.AssertMetrics(t, metricsAddress, `lexy_lost_matches_total{queue="solo"} 1`)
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
