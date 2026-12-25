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
	ListFullRegions(ctx context.Context, fleet string, now time.Time) ([]matchmaking.Region, error)
	SaveMatches(ctx context.Context, queue matchmaking.Queue, matches []matchmaking.Match, now time.Time) (int, error)
}

type FormMatchesHandler struct {
	tickets WaitingTickets
	now     func() time.Time
}

func NewFormMatchesHandler(tickets WaitingTickets, now func() time.Time) *FormMatchesHandler {
	return &FormMatchesHandler{tickets: tickets, now: now}
}

func (h *FormMatchesHandler) Handle(ctx context.Context, queue matchmaking.Queue) (int, error) {
	tickets, full, err := h.waitingTickets(ctx, queue)
	if err != nil {
		return 0, err
	}
	matches := queue.WithFullRegions(full).FormMatches(tickets, h.now())
	if len(matches) == 0 {
		return 0, nil
	}

	ctx, cancel := context.WithTimeout(ctx, databaseTimeout)
	defer cancel()
	saved, err := h.tickets.SaveMatches(ctx, queue, matches, h.now())
	if err != nil {
		return 0, fmt.Errorf("save matches: %w", err)
	}
	return saved, nil
}

func (h *FormMatchesHandler) waitingTickets(ctx context.Context, queue matchmaking.Queue) ([]*matchmaking.Ticket, []matchmaking.Region, error) {
	ctx, cancel := context.WithTimeout(ctx, databaseTimeout)
	defer cancel()
	leased, err := h.tickets.LeaseQueue(ctx, queue.Name())
	if err != nil {
		return nil, nil, fmt.Errorf("lease queue: %w", err)
	}
	if !leased {
		return nil, nil, nil
	}
	full, err := h.tickets.ListFullRegions(ctx, queue.Fleet(), h.now())
	if err != nil {
		return nil, nil, fmt.Errorf("list full regions: %w", err)
	}
	tickets, err := h.tickets.ListWaitingTickets(ctx, queue.Name(), h.now())
	if err != nil {
		return nil, nil, fmt.Errorf("list waiting tickets: %w", err)
	}
	return tickets, full, nil
}
