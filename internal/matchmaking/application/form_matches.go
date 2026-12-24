package application

import (
	"context"
	"fmt"
	"time"

	"github.com/lisboon/lexy/internal/matchmaking"
)

type WaitingTickets interface {
	LeaseQueue(ctx context.Context, queue matchmaking.QueueName) (bool, error)
	ListWaitingTickets(ctx context.Context, queue matchmaking.QueueName, now time.Time) ([]*matchmaking.Ticket, error)
	SaveMatches(ctx context.Context, queue matchmaking.QueueName, matches []matchmaking.Match, now time.Time) (int, error)
}

type FormMatchesHandler struct {
	tickets WaitingTickets
	now     func() time.Time
}

func NewFormMatchesHandler(tickets WaitingTickets, now func() time.Time) *FormMatchesHandler {
	return &FormMatchesHandler{tickets: tickets, now: now}
}

func (h *FormMatchesHandler) Handle(ctx context.Context, queue matchmaking.Queue) (int, error) {
	tickets, err := h.waitingTickets(ctx, queue.Name())
	if err != nil {
		return 0, err
	}
	matches := queue.FormMatches(tickets, h.now())
	if len(matches) == 0 {
		return 0, nil
	}

	ctx, cancel := context.WithTimeout(ctx, databaseTimeout)
	defer cancel()
	saved, err := h.tickets.SaveMatches(ctx, queue.Name(), matches, h.now())
	if err != nil {
		return 0, fmt.Errorf("save matches: %w", err)
	}
	return saved, nil
}

func (h *FormMatchesHandler) waitingTickets(ctx context.Context, queue matchmaking.QueueName) ([]*matchmaking.Ticket, error) {
	ctx, cancel := context.WithTimeout(ctx, databaseTimeout)
	defer cancel()
	leased, err := h.tickets.LeaseQueue(ctx, queue)
	if err != nil {
		return nil, fmt.Errorf("lease queue: %w", err)
	}
	if !leased {
		return nil, nil
	}
	tickets, err := h.tickets.ListWaitingTickets(ctx, queue, h.now())
	if err != nil {
		return nil, fmt.Errorf("list waiting tickets: %w", err)
	}
	return tickets, nil
}
