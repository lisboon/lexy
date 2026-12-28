package rpc

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"

	matchmakingv1 "github.com/lisboon/lexy/gen/lexy/matchmaking/v1"
	"github.com/lisboon/lexy/gen/lexy/matchmaking/v1/matchmakingv1connect"
	"github.com/lisboon/lexy/internal/matchmaking"
	"github.com/lisboon/lexy/internal/matchmaking/application"
)

var expectedErrors = []struct {
	err  error
	code connect.Code
}{
	{matchmaking.ErrInvalidTicketID, connect.CodeInvalidArgument},
	{matchmaking.ErrInvalidPlayerID, connect.CodeInvalidArgument},
	{matchmaking.ErrInvalidGroup, connect.CodeInvalidArgument},
	{matchmaking.ErrMissingSignal, connect.CodeInvalidArgument},
	{matchmaking.ErrInvalidSignal, connect.CodeInvalidArgument},
	{matchmaking.ErrMissingLatency, connect.CodeInvalidArgument},
	{matchmaking.ErrInvalidLatency, connect.CodeInvalidArgument},
	{application.ErrInvalidWait, connect.CodeInvalidArgument},
	{application.ErrQueueNotFound, connect.CodeNotFound},
	{matchmaking.ErrTicketNotFound, connect.CodeNotFound},
	{matchmaking.ErrTicketConflict, connect.CodeAlreadyExists},
	{matchmaking.ErrPlayerWaiting, connect.CodeFailedPrecondition},
	{matchmaking.ErrTicketMatched, connect.CodeFailedPrecondition},
	{matchmaking.ErrTicketExpired, connect.CodeFailedPrecondition},
	{matchmaking.ErrTicketCancelled, connect.CodeFailedPrecondition},
	{matchmaking.ErrInvalidMatchID, connect.CodeInvalidArgument},
	{matchmaking.ErrInvalidResult, connect.CodeInvalidArgument},
	{matchmaking.ErrMatchNotFound, connect.CodeNotFound},
	{matchmaking.ErrResultConflict, connect.CodeAlreadyExists},
}

type server struct {
	createTicket *application.CreateTicketHandler
	getTicket    *application.GetTicketHandler
	cancelTicket *application.CancelTicketHandler
	finishMatch  *application.FinishMatchHandler
	logger       *slog.Logger
}

func NewHandler(createTicket *application.CreateTicketHandler, getTicket *application.GetTicketHandler, cancelTicket *application.CancelTicketHandler, finishMatch *application.FinishMatchHandler, logger *slog.Logger, interceptors ...connect.ServerInterceptor) http.Handler {
	services := connect.NewServer(interceptors...)
	matchmakingv1connect.RegisterMatchmakingServiceHandler(services, &server{
		createTicket: createTicket, getTicket: getTicket, cancelTicket: cancelTicket, finishMatch: finishMatch, logger: logger,
	})

	mux := http.NewServeMux()
	connecthttp.Mount(mux, services)
	return mux
}

func (s *server) CreateTicket(ctx context.Context, request *matchmakingv1.CreateTicketRequest) (*matchmakingv1.CreateTicketResponse, error) {
	err := s.createTicket.Handle(ctx, matchmaking.QueueName(request.GetQueue()), matchmaking.TicketRequest{
		ID:        matchmaking.TicketID(request.GetTicketId()),
		Players:   toPlayers(request.GetPlayerIds()),
		Signals:   toSignals(request.GetSignals()),
		Latencies: toLatencies(request.GetLatenciesMs()),
	})
	if err != nil {
		return nil, s.failure(ctx, "create ticket", slog.String("ticket_id", request.GetTicketId()), err)
	}
	return &matchmakingv1.CreateTicketResponse{}, nil
}

func (s *server) GetTicket(ctx context.Context, request *matchmakingv1.GetTicketRequest) (*matchmakingv1.GetTicketResponse, error) {
	progress, err := s.getTicket.Handle(ctx, request.GetTicketId(), time.Duration(request.GetWaitSeconds())*time.Second)
	if err != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, s.failure(ctx, "get ticket", slog.String("ticket_id", request.GetTicketId()), err)
	}
	return &matchmakingv1.GetTicketResponse{Status: toStatus(progress.Status), Match: toMatch(progress.Match)}, nil
}

func (s *server) CancelTicket(ctx context.Context, request *matchmakingv1.CancelTicketRequest) (*matchmakingv1.CancelTicketResponse, error) {
	if err := s.cancelTicket.Handle(ctx, request.GetTicketId()); err != nil {
		return nil, s.failure(ctx, "cancel ticket", slog.String("ticket_id", request.GetTicketId()), err)
	}
	return &matchmakingv1.CancelTicketResponse{}, nil
}

func (s *server) FinishMatch(ctx context.Context, request *matchmakingv1.FinishMatchRequest) (*matchmakingv1.FinishMatchResponse, error) {
	if err := s.finishMatch.Handle(ctx, request.GetMatchId(), request.GetResult().AsMap()); err != nil {
		return nil, s.failure(ctx, "finish match", slog.String("match_id", request.GetMatchId()), err)
	}
	return &matchmakingv1.FinishMatchResponse{}, nil
}

func (s *server) failure(ctx context.Context, action string, id slog.Attr, err error) error {
	for _, expected := range expectedErrors {
		if errors.Is(err, expected.err) {
			return connect.NewError(expected.code, expected.err.Error())
		}
	}
	s.logger.ErrorContext(ctx, action+" failed", id, "error", err)
	return connect.NewError(connect.CodeUnavailable, "the request was not confirmed, send it again")
}

func toPlayers(ids []string) []matchmaking.PlayerID {
	players := make([]matchmaking.PlayerID, len(ids))
	for i, id := range ids {
		players[i] = matchmaking.PlayerID(id)
	}
	return players
}

func toSignals(values map[string]float64) map[matchmaking.Signal]float64 {
	signals := make(map[matchmaking.Signal]float64, len(values))
	for name, value := range values {
		signals[matchmaking.Signal(name)] = value
	}
	return signals
}

func toLatencies(values map[string]int32) map[matchmaking.Region]int {
	latencies := make(map[matchmaking.Region]int, len(values))
	for region, latency := range values {
		latencies[matchmaking.Region(region)] = int(latency)
	}
	return latencies
}

func toStatus(status matchmaking.Status) matchmakingv1.TicketStatus {
	switch status {
	case matchmaking.StatusWaiting:
		return matchmakingv1.TicketStatus_TICKET_STATUS_WAITING
	case matchmaking.StatusMatched:
		return matchmakingv1.TicketStatus_TICKET_STATUS_MATCHED
	case matchmaking.StatusCancelled:
		return matchmakingv1.TicketStatus_TICKET_STATUS_CANCELLED
	default:
		return matchmakingv1.TicketStatus_TICKET_STATUS_EXPIRED
	}
}

func toMatch(match application.Match) *matchmakingv1.Match {
	if match.ID == "" {
		return nil
	}
	teams := make([]*matchmakingv1.Team, len(match.Teams))
	for i, players := range match.Teams {
		teams[i] = &matchmakingv1.Team{}
		for _, player := range players {
			teams[i].PlayerIds = append(teams[i].PlayerIds, string(player))
		}
	}
	return &matchmakingv1.Match{
		MatchId: string(match.ID), Region: string(match.Region), Address: match.Address, Port: match.Port, Teams: teams,
	}
}
