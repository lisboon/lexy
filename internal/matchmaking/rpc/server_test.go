package rpc_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"

	matchmakingv1 "github.com/lisboon/lexy/gen/lexy/matchmaking/v1"
	"github.com/lisboon/lexy/gen/lexy/matchmaking/v1/matchmakingv1connect"
	"github.com/lisboon/lexy/internal/matchmaking"
	"github.com/lisboon/lexy/internal/matchmaking/application"
	"github.com/lisboon/lexy/internal/matchmaking/rpc"
)

type fakeTickets struct {
	delay   time.Duration
	created *matchmaking.Ticket
	result  matchmaking.Result
	status  matchmaking.Status
	err     error
}

func (f *fakeTickets) CreateTicket(_ context.Context, ticket *matchmaking.Ticket) error {
	f.created = ticket
	return f.err
}

func (f *fakeTickets) UpdateTicket(context.Context, matchmaking.TicketID, func(*matchmaking.Ticket) error) error {
	return f.err
}

func (f *fakeTickets) FindTicket(_ context.Context, id matchmaking.TicketID) (*matchmaking.Ticket, error) {
	time.Sleep(f.delay)
	return matchmaking.RestoreTicket(matchmaking.TicketRecord{ID: id, Status: f.status, ExpiresAt: time.Now().Add(time.Minute)}), f.err
}

func (f *fakeTickets) FindMatch(context.Context, matchmaking.TicketID) (application.Match, error) {
	return application.Match{ID: "match", Region: "sa-east", Address: "10.0.0.1", Port: 7152, Teams: [][]matchmaking.PlayerID{{"a", "b"}, {"c"}}}, nil
}

func (f *fakeTickets) FinishMatch(_ context.Context, id matchmaking.MatchID, result matchmaking.Result, _ time.Time) error {
	if id == "match" {
		f.result = result
	}
	return f.err
}

func newHandler(t *testing.T, tickets *fakeTickets, logger *slog.Logger) http.Handler {
	t.Helper()
	queue, err := matchmaking.NewQueue(matchmaking.Rules{
		Name: "ranked", Teams: matchmaking.Range{Min: 2, Max: 2}, TeamSize: matchmaking.Range{Min: 2, Max: 2}, TicketLifetime: time.Minute,
		Goals:   []matchmaking.Goal{{Signal: "skill", Measure: matchmaking.MeasureSpread, Ideal: 100, Limit: 100}},
		Regions: matchmaking.Regions{Names: []matchmaking.Region{"sa-east"}, Ideal: 80, Limit: 160},
	})
	if err != nil {
		t.Fatalf("NewQueue: %v", err)
	}
	return rpc.NewHandler(
		application.NewCreateTicketHandler(map[matchmaking.QueueName]matchmaking.Queue{"ranked": queue}, tickets, time.Now),
		application.NewGetTicketHandler(tickets, nil, time.Now),
		application.NewCancelTicketHandler(tickets, time.Now),
		application.NewFinishMatchHandler(tickets, time.Now),
		logger,
	)
}

func newClient(t *testing.T, tickets *fakeTickets, options ...connecthttp.Option) matchmakingv1connect.MatchmakingServiceClient {
	t.Helper()
	server := httptest.NewUnstartedServer(newHandler(t, tickets, slog.New(slog.DiscardHandler)))
	server.EnableHTTP2 = true
	server.StartTLS()
	t.Cleanup(server.Close)
	return matchmakingv1connect.NewMatchmakingServiceClient(
		connect.NewClient(connecthttp.NewTransport(server.Client(), server.URL, options...)))
}

func TestTicketsOverEveryProtocol(t *testing.T) {
	protocols := map[string][]connecthttp.Option{
		"connect": nil,
		"json":    {connecthttp.WithProtoJSON()},
		"grpc":    {connecthttp.WithGRPC()},
	}
	for name, options := range protocols {
		t.Run(name, func(t *testing.T) {
			tickets := &fakeTickets{status: matchmaking.StatusMatched}
			client := newClient(t, tickets, options...)

			if _, err := client.CreateTicket(t.Context(), &matchmakingv1.CreateTicketRequest{
				TicketId: "1", Queue: "ranked", PlayerIds: []string{"a", "b"}, Signals: map[string]float64{"skill": 1500.5}, LatenciesMs: map[string]int32{"sa-east": 20},
			}); err != nil {
				t.Fatalf("CreateTicket: %v", err)
			}
			got, err := client.GetTicket(t.Context(), &matchmakingv1.GetTicketRequest{TicketId: "1", WaitSeconds: 30})
			if err != nil {
				t.Fatalf("GetTicket: %v", err)
			}
			if _, err := client.CancelTicket(t.Context(), &matchmakingv1.CancelTicketRequest{TicketId: "1"}); err != nil {
				t.Fatalf("CancelTicket: %v", err)
			}
			result, err := structpb.NewStruct(map[string]any{"winner": 1, "score": []any{13, 9}})
			if err != nil {
				t.Fatalf("NewStruct: %v", err)
			}
			if _, err := client.FinishMatch(t.Context(), &matchmakingv1.FinishMatchRequest{MatchId: "match", Result: result}); err != nil {
				t.Fatalf("FinishMatch: %v", err)
			}

			if want := matchmaking.Result(`{"score":[13,9],"winner":1}`); tickets.result != want {
				t.Errorf("result = %s, want %s", tickets.result, want)
			}
			record := tickets.created.Record()
			if record.ID != "1" || record.Queue != "ranked" || fmt.Sprint(record.Players) != "[a b]" || record.Signals["skill"] != 1500.5 || record.Latencies["sa-east"] != 20 {
				t.Errorf("created = %+v", record)
			}
			want := &matchmakingv1.GetTicketResponse{
				Status: matchmakingv1.TicketStatus_TICKET_STATUS_MATCHED,
				Match:  &matchmakingv1.Match{MatchId: "match", Region: "sa-east", Address: "10.0.0.1", Port: 7152, Teams: []*matchmakingv1.Team{{PlayerIds: []string{"a", "b"}}, {PlayerIds: []string{"c"}}}},
			}
			if !proto.Equal(got, want) {
				t.Errorf("ticket = %v, want %v", got, want)
			}
		})
	}
}

func TestMatchFinishesWithoutAResult(t *testing.T) {
	tickets := &fakeTickets{}

	_, err := newClient(t, tickets).FinishMatch(t.Context(), &matchmakingv1.FinishMatchRequest{MatchId: "match"})

	if err != nil || tickets.result != "{}" {
		t.Fatalf("result = %q, err = %v, want {}", tickets.result, err)
	}
}

func TestGetTicketReportsEveryStatus(t *testing.T) {
	tests := map[matchmaking.Status]matchmakingv1.TicketStatus{
		matchmaking.StatusWaiting:   matchmakingv1.TicketStatus_TICKET_STATUS_WAITING,
		matchmaking.StatusCancelled: matchmakingv1.TicketStatus_TICKET_STATUS_CANCELLED,
		matchmaking.StatusExpired:   matchmakingv1.TicketStatus_TICKET_STATUS_EXPIRED,
	}
	for status, want := range tests {
		got, err := newClient(t, &fakeTickets{status: status}).GetTicket(t.Context(), &matchmakingv1.GetTicketRequest{TicketId: "1"})

		if err != nil || got.GetStatus() != want || got.GetMatch() != nil {
			t.Errorf("ticket = %v, err = %v, want status %v without a match", got, err, want)
		}
	}
}

func TestErrorsHaveACode(t *testing.T) {
	failure := errors.New("password of the database")
	tests := map[error]connect.Code{
		matchmaking.ErrTicketNotFound:  connect.CodeNotFound,
		matchmaking.ErrTicketConflict:  connect.CodeAlreadyExists,
		matchmaking.ErrPlayerWaiting:   connect.CodeFailedPrecondition,
		matchmaking.ErrTicketMatched:   connect.CodeFailedPrecondition,
		matchmaking.ErrTicketExpired:   connect.CodeFailedPrecondition,
		matchmaking.ErrTicketCancelled: connect.CodeFailedPrecondition,
		matchmaking.ErrMatchNotFound:   connect.CodeNotFound,
		matchmaking.ErrResultConflict:  connect.CodeAlreadyExists,
		failure:                        connect.CodeUnavailable,
	}
	for cause, want := range tests {
		t.Run(cause.Error(), func(t *testing.T) {
			client := newClient(t, &fakeTickets{err: cause})
			_, createErr := client.CreateTicket(t.Context(), &matchmakingv1.CreateTicketRequest{
				TicketId: "1", Queue: "ranked", PlayerIds: []string{"a"}, Signals: map[string]float64{"skill": 1}, LatenciesMs: map[string]int32{"sa-east": 20},
			})
			_, getErr := client.GetTicket(t.Context(), &matchmakingv1.GetTicketRequest{TicketId: "1"})
			_, cancelErr := client.CancelTicket(t.Context(), &matchmakingv1.CancelTicketRequest{TicketId: "1"})

			_, finishErr := client.FinishMatch(t.Context(), &matchmakingv1.FinishMatchRequest{MatchId: "match"})

			for _, err := range []error{createErr, getErr, cancelErr, finishErr} {
				if connect.CodeOf(err) != want {
					t.Errorf("err = %v, want code %v", err, want)
				}
				if strings.Contains(err.Error(), failure.Error()) {
					t.Errorf("err = %v, leaks the cause", err)
				}
			}
		})
	}
}

func TestOnlyFailuresOfTheServiceAreLogged(t *testing.T) {
	const create, get, cancel, finish = matchmakingv1connect.MatchmakingServiceCreateTicketProcedure, matchmakingv1connect.MatchmakingServiceGetTicketProcedure,
		matchmakingv1connect.MatchmakingServiceCancelTicketProcedure, matchmakingv1connect.MatchmakingServiceFinishMatchProcedure

	tests := map[string]struct {
		procedure string
		patience  time.Duration
		leaves    bool
		logged    bool
		status    int
	}{
		"read fails":                              {get, time.Minute, false, true, http.StatusServiceUnavailable},
		"read of a caller that is gone":           {get, time.Minute, true, false, 499},
		"read of a caller that waited too little": {get, time.Millisecond, false, false, http.StatusGatewayTimeout},
		"creation of a caller that is gone":       {create, time.Minute, true, true, http.StatusServiceUnavailable},
		"cancellation of a caller that is gone":   {cancel, time.Minute, true, true, http.StatusServiceUnavailable},
		"result of a server that is gone":         {finish, time.Minute, true, true, http.StatusServiceUnavailable},
	}
	for name, test := range tests {
		synctest.Test(t, func(t *testing.T) {
			ctx, leave := context.WithTimeout(t.Context(), test.patience)
			defer leave()
			if test.leaves {
				leave()
			}
			var logs bytes.Buffer
			handler := newHandler(t, &fakeTickets{delay: time.Second, err: errors.New("database unavailable")}, slog.New(slog.NewTextHandler(&logs, nil)))
			body, id := `{"ticketId":"1"}`, "ticket_id=1"
			if test.procedure == create {
				body = `{"ticketId":"1","queue":"ranked","playerIds":["a"],"signals":{"skill":1},"latenciesMs":{"sa-east":20}}`
			}
			if test.procedure == finish {
				body, id = `{"matchId":"1"}`, "match_id=1"
			}
			request := httptest.NewRequestWithContext(ctx, http.MethodPost, test.procedure, strings.NewReader(body))
			request.Header.Set("Content-Type", "application/json")

			response := httptest.NewRecorder()

			handler.ServeHTTP(response, request)

			if logged := strings.Contains(logs.String(), "level=ERROR") && strings.Contains(logs.String(), id); logged != test.logged || response.Code != test.status {
				t.Errorf("%s: logged an error with %s = %v, status %d, want %v, %d: %s", name, id, logged, response.Code, test.logged, test.status, logs.String())
			}
		})
	}
}

func TestInvalidRequestsAreRejected(t *testing.T) {
	skill, near := map[string]float64{"skill": 1}, map[string]int32{"sa-east": 20}
	tests := map[string]struct {
		request *matchmakingv1.CreateTicketRequest
		want    connect.Code
	}{
		"no id":          {&matchmakingv1.CreateTicketRequest{Queue: "ranked", PlayerIds: []string{"a"}, Signals: skill, LatenciesMs: near}, connect.CodeInvalidArgument},
		"no players":     {&matchmakingv1.CreateTicketRequest{TicketId: "1", Queue: "ranked", Signals: skill, LatenciesMs: near}, connect.CodeInvalidArgument},
		"invalid player": {&matchmakingv1.CreateTicketRequest{TicketId: "1", Queue: "ranked", PlayerIds: []string{""}, Signals: skill, LatenciesMs: near}, connect.CodeInvalidArgument},
		"no signal":      {&matchmakingv1.CreateTicketRequest{TicketId: "1", Queue: "ranked", PlayerIds: []string{"a"}, LatenciesMs: near}, connect.CodeInvalidArgument},
		"huge signal":    {&matchmakingv1.CreateTicketRequest{TicketId: "1", Queue: "ranked", PlayerIds: []string{"a"}, Signals: map[string]float64{"skill": 1e12}, LatenciesMs: near}, connect.CodeInvalidArgument},
		"no latency":     {&matchmakingv1.CreateTicketRequest{TicketId: "1", Queue: "ranked", PlayerIds: []string{"a"}, Signals: skill}, connect.CodeInvalidArgument},
		"huge latency":   {&matchmakingv1.CreateTicketRequest{TicketId: "1", Queue: "ranked", PlayerIds: []string{"a"}, Signals: skill, LatenciesMs: map[string]int32{"sa-east": 10_001}}, connect.CodeInvalidArgument},
		"unknown queue":  {&matchmakingv1.CreateTicketRequest{TicketId: "1", Queue: "casual", PlayerIds: []string{"a"}}, connect.CodeNotFound},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := newClient(t, &fakeTickets{}).CreateTicket(t.Context(), test.request); connect.CodeOf(err) != test.want {
				t.Fatalf("err = %v, want code %v", err, test.want)
			}
		})
	}
	for _, request := range []*matchmakingv1.FinishMatchRequest{
		{},
		{MatchId: "match", Result: &structpb.Struct{Fields: map[string]*structpb.Value{"name": structpb.NewStringValue(strings.Repeat("a", 64<<10))}}},
	} {
		if _, err := newClient(t, &fakeTickets{}).FinishMatch(t.Context(), request); connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Fatalf("err = %v, want code %v", err, connect.CodeInvalidArgument)
		}
	}
	if _, err := newClient(t, &fakeTickets{}).GetTicket(t.Context(), &matchmakingv1.GetTicketRequest{TicketId: "1", WaitSeconds: 31}); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("err = %v, want code %v", err, connect.CodeInvalidArgument)
	}
}
