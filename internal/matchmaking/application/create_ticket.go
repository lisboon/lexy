package application

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/lisboon/lexy/internal/matchmaking"
)

const databaseTimeout = 5 * time.Second

var ErrQueueNotFound = errors.New("matchmaking: queue does not exist")

type TicketCreator interface {
	CreateTicket(ctx context.Context, ticket *matchmaking.Ticket) error
}

type TicketRequest struct {
	TicketID string
	Queue    string
	Players  []matchmaking.PlayerID
	Signals  map[matchmaking.Signal]float64
}

type CreateTicketHandler struct {
	queues  map[matchmaking.QueueName]matchmaking.Queue
	creator TicketCreator
	now     func() time.Time
}

func NewCreateTicketHandler(queues map[matchmaking.QueueName]matchmaking.Queue, creator TicketCreator, now func() time.Time) *CreateTicketHandler {
	return &CreateTicketHandler{queues: queues, creator: creator, now: now}
}

func (h *CreateTicketHandler) Handle(ctx context.Context, request TicketRequest) error {
	queue, found := h.queues[matchmaking.QueueName(request.Queue)]
	if !found {
		return ErrQueueNotFound
	}
	ticket, err := queue.NewTicket(matchmaking.TicketID(request.TicketID), request.Players, request.Signals, h.now())
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), databaseTimeout)
	defer cancel()
	if err := h.creator.CreateTicket(ctx, ticket); err != nil {
		return fmt.Errorf("create ticket: %w", err)
	}
	return nil
}
