package monitoring_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/VictoriaMetrics/metrics"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lisboon/lexy/internal/platform/monitoring"
)

func TestRequestsAreCountedByMethodAndCode(t *testing.T) {
	set := metrics.NewSet()
	for _, err := range []error{nil, nil, connect.NewError(connect.CodeNotFound, "missing"), context.Canceled, context.DeadlineExceeded} {
		answer := monitoring.CountRequests(set)(func(context.Context, connect.Spec, connect.ServerStream) error { return err })

		if got := answer(t.Context(), connect.Spec{Procedure: "/lexy.Service/Get"}, nil); !errors.Is(got, err) {
			t.Fatalf("err = %v, want %v", got, err)
		}
	}

	page := read(t, monitoring.NewHandler(set))
	for _, line := range []string{
		`lexy_requests_total{method="Get",code="ok"} 2`,
		`lexy_requests_total{method="Get",code="not_found"} 1`,
		`lexy_requests_total{method="Get",code="canceled"} 1`,
		`lexy_requests_total{method="Get",code="deadline_exceeded"} 1`,
		`lexy_request_duration_seconds_count{method="Get"} 5`,
		"go_goroutines ",
	} {
		if !strings.Contains(page, line) {
			t.Errorf("the page has no %s:\n%s", line, page)
		}
	}
}

func TestConnectionsAreShown(t *testing.T) {
	pool, err := pgxpool.New(t.Context(), "postgres://localhost/unused?pool_max_conns=7")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer pool.Close()
	set := metrics.NewSet()

	monitoring.CountConnections(set, pool)

	page := read(t, monitoring.NewHandler(set))
	if !strings.Contains(page, "lexy_database_connections_in_use 0\n") || !strings.Contains(page, "lexy_database_connections_max 7\n") {
		t.Fatalf("page = %s, want 0 of 7 connections", page)
	}
}

func read(t *testing.T, handler http.Handler) string {
	t.Helper()
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/metrics", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
	return recorder.Body.String()
}
