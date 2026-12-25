package rpc_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"google.golang.org/protobuf/proto"

	inventoryv1 "github.com/lisboon/lexy/gen/lexy/inventory/v1"
	"github.com/lisboon/lexy/gen/lexy/inventory/v1/inventoryv1connect"
	"github.com/lisboon/lexy/internal/inventory"
	"github.com/lisboon/lexy/internal/inventory/application"
	"github.com/lisboon/lexy/internal/inventory/rpc"
)

type repositoryFunc func(ctx context.Context, update func(*inventory.Ledger)) error

func (f repositoryFunc) UpdateLedger(ctx context.Context, _ []inventory.Transaction, update func(*inventory.Ledger)) error {
	return f(ctx, update)
}

func newLedger() *inventory.Ledger {
	return inventory.NewLedger(
		make(map[inventory.PlayerID]*inventory.Inventory),
		make(map[inventory.TransactionID]inventory.Transaction),
	)
}

func inMemory() repositoryFunc {
	ledger := newLedger()
	return func(_ context.Context, update func(*inventory.Ledger)) error {
		update(ledger)
		return nil
	}
}

type readerFunc func(playerID inventory.PlayerID, after inventory.ItemID, limit int32) ([]inventory.Stack, error)

func (f readerFunc) ListStacks(_ context.Context, playerID inventory.PlayerID, after inventory.ItemID, limit int32) ([]inventory.Stack, error) {
	return f(playerID, after, limit)
}

func newHandler(repository application.Repository) http.Handler {
	return newHandlerWithReader(repository, nil)
}

func newHandlerWithReader(repository application.Repository, reader application.StackReader) http.Handler {
	return rpc.NewHandler(
		application.NewApplyTransactionsHandler(repository),
		application.NewGetInventoryHandler(reader),
		slog.New(slog.DiscardHandler),
	)
}

func startServer(t *testing.T, handler http.Handler) *httptest.Server {
	t.Helper()
	server := httptest.NewUnstartedServer(handler)
	server.EnableHTTP2 = true
	server.StartTLS()
	t.Cleanup(server.Close)
	return server
}

func newClient(server *httptest.Server, options ...connecthttp.Option) inventoryv1connect.InventoryServiceClient {
	return inventoryv1connect.NewInventoryServiceClient(
		connect.NewClient(connecthttp.NewTransport(server.Client(), server.URL, options...)))
}

func gold(transactionID, playerID string, quantity int64) *inventoryv1.Transaction {
	return &inventoryv1.Transaction{
		TransactionId: transactionID,
		Changes:       []*inventoryv1.Change{{PlayerId: playerID, ItemId: "gold", Quantity: quantity}},
		Reason:        "match_reward",
	}
}

func TestApplyTransactionsReportsEveryStatus(t *testing.T) {
	protocols := map[string][]connecthttp.Option{
		"connect": nil,
		"json":    {connecthttp.WithProtoJSON()},
		"grpc":    {connecthttp.WithGRPC()},
	}
	for name, options := range protocols {
		t.Run(name, func(t *testing.T) {
			server := startServer(t, newHandler(inMemory()))
			client := newClient(server, options...)

			response, err := client.ApplyTransactions(t.Context(), &inventoryv1.ApplyTransactionsRequest{Transactions: []*inventoryv1.Transaction{
				gold("1", "a", math.MaxInt64), gold("1", "a", math.MaxInt64), gold("1", "a", 1), gold("2", "a", 1), gold("3", "b", -1), gold("4", "b", 0),
			}})
			if err != nil {
				t.Fatalf("ApplyTransactions: %v", err)
			}

			want := []inventoryv1.TransactionStatus{
				inventoryv1.TransactionStatus_TRANSACTION_STATUS_APPLIED,
				inventoryv1.TransactionStatus_TRANSACTION_STATUS_ALREADY_APPLIED,
				inventoryv1.TransactionStatus_TRANSACTION_STATUS_CONFLICT,
				inventoryv1.TransactionStatus_TRANSACTION_STATUS_QUANTITY_OVERFLOW,
				inventoryv1.TransactionStatus_TRANSACTION_STATUS_INSUFFICIENT_QUANTITY,
				inventoryv1.TransactionStatus_TRANSACTION_STATUS_INVALID,
			}
			if len(response.GetResults()) != len(want) {
				t.Fatalf("got %d results, want %d", len(response.GetResults()), len(want))
			}
			for i, result := range response.GetResults() {
				if result.GetStatus() != want[i] {
					t.Errorf("results[%d] = %v, want %v", i, result, want[i])
				}
			}
		})
	}
}

func TestApplyTransactionsAcceptsPlainJSON(t *testing.T) {
	server := startServer(t, newHandler(inMemory()))
	body := `{"transactions":[{"transactionId":"1","changes":[{"playerId":"a","itemId":"gold","quantity":5}],"reason":"match_reward"}]}`

	response, err := server.Client().Post(
		server.URL+inventoryv1connect.InventoryServiceApplyTransactionsProcedure, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("Post: %v", err)
	}
	defer func() { _ = response.Body.Close() }()
	got, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}

	if response.StatusCode != http.StatusOK || !strings.Contains(string(got), "TRANSACTION_STATUS_APPLIED") {
		t.Fatalf("status = %d, body = %s", response.StatusCode, got)
	}
}

func TestApplyTransactionsRejectsWholeCall(t *testing.T) {
	failure := errors.New("password of the database")
	failing := repositoryFunc(func(context.Context, func(*inventory.Ledger)) error { return failure })
	oversized := gold("1", "a", 1)
	oversized.Reason = strings.Repeat("a", 5<<20)

	tests := map[string]struct {
		repository   application.Repository
		transactions []*inventoryv1.Transaction
		want         connect.Code
	}{
		"empty batch":      {inMemory(), nil, connect.CodeInvalidArgument},
		"oversized body":   {inMemory(), []*inventoryv1.Transaction{oversized}, connect.CodeResourceExhausted},
		"database failure": {failing, []*inventoryv1.Transaction{gold("1", "a", 1)}, connect.CodeUnavailable},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			server := startServer(t, newHandler(test.repository))
			client := newClient(server)

			_, err := client.ApplyTransactions(t.Context(), &inventoryv1.ApplyTransactionsRequest{Transactions: test.transactions})

			if connect.CodeOf(err) != test.want {
				t.Fatalf("err = %v, want code %v", err, test.want)
			}
			if strings.Contains(err.Error(), failure.Error()) {
				t.Fatalf("err = %v, leaks the cause", err)
			}
		})
	}
}

func TestApplyTransactionsFinishesAfterCallerDisconnects(t *testing.T) {
	protocols := map[string][]connecthttp.Option{
		"connect": nil,
		"grpc":    {connecthttp.WithGRPC()},
	}
	for name, options := range protocols {
		t.Run(name, func(t *testing.T) {
			received := make(chan struct{})
			disconnected := make(chan struct{})
			finished := make(chan error, 1)
			ledger := newLedger()
			handler := newHandler(repositoryFunc(func(ctx context.Context, update func(*inventory.Ledger)) error {
				close(received)
				<-disconnected
				update(ledger)
				finished <- ctx.Err()
				return ctx.Err()
			}))
			server := startServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				context.AfterFunc(r.Context(), func() { close(disconnected) })
				handler.ServeHTTP(w, r)
			}))
			client := newClient(server, options...)
			ctx, disconnect := context.WithCancel(t.Context())
			go func() {
				<-received
				disconnect()
			}()

			if _, err := client.ApplyTransactions(ctx, &inventoryv1.ApplyTransactionsRequest{Transactions: []*inventoryv1.Transaction{gold("1", "a", 5)}}); connect.CodeOf(err) != connect.CodeCanceled {
				t.Fatalf("err = %v, want code %v", err, connect.CodeCanceled)
			}

			select {
			case err := <-finished:
				if err != nil {
					t.Fatalf("batch was interrupted: %v", err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("batch did not finish")
			}
			if got := ledger.Quantity("a", "gold"); got != 5 {
				t.Fatalf("gold = %d, want 5", got)
			}
		})
	}
}

func TestGetInventoryReturnsThePage(t *testing.T) {
	reader := readerFunc(func(playerID inventory.PlayerID, after inventory.ItemID, limit int32) ([]inventory.Stack, error) {
		if playerID != "a" || after != "gold" || limit != 2 {
			t.Errorf("read player %q after %q with limit %d, want a, gold and 2", playerID, after, limit)
		}
		return []inventory.Stack{{ItemID: "iron", Quantity: 3}, {ItemID: "wood", Quantity: 1}}, nil
	})
	client := newClient(startServer(t, newHandlerWithReader(inMemory(), reader)))

	response, err := client.GetInventory(t.Context(), &inventoryv1.GetInventoryRequest{PlayerId: "a", PageSize: 1, PageToken: "gold"})
	if err != nil {
		t.Fatalf("GetInventory: %v", err)
	}

	want := &inventoryv1.GetInventoryResponse{Items: []*inventoryv1.Item{{ItemId: "iron", Quantity: 3}}, NextPageToken: "iron"}
	if !proto.Equal(response, want) {
		t.Fatalf("response = %v, want %v", response, want)
	}
}

func TestGetInventoryRejectsCall(t *testing.T) {
	failure := errors.New("password of the database")
	reader := readerFunc(func(inventory.PlayerID, inventory.ItemID, int32) ([]inventory.Stack, error) { return nil, failure })

	tests := map[string]struct {
		request *inventoryv1.GetInventoryRequest
		want    connect.Code
	}{
		"no player":          {&inventoryv1.GetInventoryRequest{}, connect.CodeInvalidArgument},
		"invalid page token": {&inventoryv1.GetInventoryRequest{PlayerId: "a", PageToken: "a b"}, connect.CodeInvalidArgument},
		"negative page size": {&inventoryv1.GetInventoryRequest{PlayerId: "a", PageSize: -1}, connect.CodeInvalidArgument},
		"database failure":   {&inventoryv1.GetInventoryRequest{PlayerId: "a"}, connect.CodeUnavailable},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			client := newClient(startServer(t, newHandlerWithReader(inMemory(), reader)))

			_, err := client.GetInventory(t.Context(), test.request)

			if connect.CodeOf(err) != test.want {
				t.Fatalf("err = %v, want code %v", err, test.want)
			}
			if strings.Contains(err.Error(), failure.Error()) {
				t.Fatalf("err = %v, leaks the cause", err)
			}
		})
	}
}

func TestGetInventoryLogsOnlyRealFailures(t *testing.T) {
	failing := readerFunc(func(inventory.PlayerID, inventory.ItemID, int32) ([]inventory.Stack, error) {
		time.Sleep(time.Second)
		return nil, errors.New("database unavailable")
	})
	tests := map[string]struct {
		patience time.Duration
		leaves   bool
		logged   bool
		status   int
	}{
		"database failure":         {time.Minute, false, true, http.StatusServiceUnavailable},
		"caller is gone":           {time.Minute, true, false, 499},
		"caller waited too little": {time.Millisecond, false, false, http.StatusGatewayTimeout},
	}
	for name, test := range tests {
		synctest.Test(t, func(t *testing.T) {
			ctx, leave := context.WithTimeout(t.Context(), test.patience)
			defer leave()
			if test.leaves {
				leave()
			}
			var logs bytes.Buffer
			handler := rpc.NewHandler(
				application.NewApplyTransactionsHandler(inMemory()),
				application.NewGetInventoryHandler(failing),
				slog.New(slog.NewTextHandler(&logs, nil)),
			)
			request := httptest.NewRequestWithContext(ctx, http.MethodPost,
				inventoryv1connect.InventoryServiceGetInventoryProcedure, strings.NewReader(`{"playerId":"a"}`))
			request.Header.Set("Content-Type", "application/json")

			response := httptest.NewRecorder()

			handler.ServeHTTP(response, request)

			if logged := strings.Contains(logs.String(), "level=ERROR"); logged != test.logged || response.Code != test.status {
				t.Errorf("%s: logged an error = %v, status %d, want %v, %d: %s", name, logged, response.Code, test.logged, test.status, logs.String())
			}
		})
	}
}
