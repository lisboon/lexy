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

type CreateTicketHandler struct {
	queues  map[matchmaking.QueueName]matchmaking.Queue
	creator TicketCreator
	now     func() time.Time
}

func NewCreateTicketHandler(queues map[matchmaking.QueueName]matchmaking.Queue, creator TicketCreator, now func() time.Time) *CreateTicketHandler {
	return &CreateTicketHandler{queues: queues, creator: creator, now: now}
}

func (h *CreateTicketHandler) Handle(ctx context.Context, name matchmaking.QueueName, request matchmaking.TicketRequest) error {
	queue, found := h.queues[name]
	if !found {
		return ErrQueueNotFound
	}
	ticket, err := queue.NewTicket(request, h.now())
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
