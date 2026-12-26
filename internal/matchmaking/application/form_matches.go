package application

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/lisboon/lexy/internal/matchmaking"
)

const (
	forgottenAfter  = time.Minute
	scarceAfterFull = 10 * time.Second
	scarceMatches   = 10
)

type WaitingTickets interface {
	LeaseQueue(ctx context.Context, queue matchmaking.QueueName) (bool, error)
	ReleaseForgottenMatches(ctx context.Context, queue matchmaking.QueueName, askedBefore, now time.Time) error
	ListWaitingTickets(ctx context.Context, queue matchmaking.QueueName, now time.Time) ([]*matchmaking.Ticket, error)
	ListFullRegions(ctx context.Context, fleet string, now time.Time) ([]matchmaking.Region, error)
	SaveMatches(ctx context.Context, queue matchmaking.Queue, matches []matchmaking.Match, now time.Time) ([]matchmaking.Match, error)
}

type round struct {
	tickets []*matchmaking.Ticket
	full    []matchmaking.Region
	scarce  []matchmaking.Region
}

type FormMatchesHandler struct {
	tickets WaitingTickets
	now     func() time.Time
}

func NewFormMatchesHandler(tickets WaitingTickets, now func() time.Time) *FormMatchesHandler {
	return &FormMatchesHandler{tickets: tickets, now: now}
}

func (h *FormMatchesHandler) Handle(ctx context.Context, queue matchmaking.Queue) (int, error) {
	round, err := h.startRound(ctx, queue)
	if err != nil {
		return 0, err
	}
	matches := oldestOf(queue.WithFullRegions(round.full).FormMatches(round.tickets, h.now()), round.scarce)
	if len(matches) == 0 {
		return 0, nil
	}

	ctx, cancel := context.WithTimeout(ctx, databaseTimeout)
	defer cancel()
	saved, err := h.tickets.SaveMatches(ctx, queue, matches, h.now())
	if err != nil {
		return 0, fmt.Errorf("save matches: %w", err)
	}
	return len(saved), nil
}

func (h *FormMatchesHandler) startRound(ctx context.Context, queue matchmaking.Queue) (round, error) {
	ctx, cancel := context.WithTimeout(ctx, databaseTimeout)
	defer cancel()
	leased, err := h.tickets.LeaseQueue(ctx, queue.Name())
	if err != nil {
		return round{}, fmt.Errorf("lease queue: %w", err)
	}
	if !leased {
		return round{}, nil
	}
	now := h.now()
	if err := h.tickets.ReleaseForgottenMatches(ctx, queue.Name(), now.Add(-forgottenAfter), now); err != nil {
		return round{}, fmt.Errorf("release forgotten matches: %w", err)
	}
	full, err := h.tickets.ListFullRegions(ctx, queue.Fleet(), now)
	if err != nil {
		return round{}, fmt.Errorf("list full regions: %w", err)
	}
	scarce, err := h.tickets.ListFullRegions(ctx, queue.Fleet(), now.Add(-scarceAfterFull))
	if err != nil {
		return round{}, fmt.Errorf("list scarce regions: %w", err)
	}
	tickets, err := h.tickets.ListWaitingTickets(ctx, queue.Name(), now)
	if err != nil {
		return round{}, fmt.Errorf("list waiting tickets: %w", err)
	}
	return round{tickets: tickets, full: full, scarce: scarce}, nil
}

func oldestOf(matches []matchmaking.Match, scarce []matchmaking.Region) []matchmaking.Match {
	var oldest []matchmaking.Match
	formed := make(map[matchmaking.Region]int)
	for _, match := range matches {
		formed[match.Region]++
		if formed[match.Region] <= scarceMatches || !slices.Contains(scarce, match.Region) {
			oldest = append(oldest, match)
		}
	}
	return oldest
}
