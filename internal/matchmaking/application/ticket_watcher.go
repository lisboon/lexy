package application

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/lisboon/lexy/internal/matchmaking"
)

type SettledTickets interface {
	ListSettledTickets(ctx context.Context, ids []matchmaking.TicketID, now time.Time) ([]matchmaking.TicketID, error)
}

type TicketWatcher struct {
	tickets  SettledTickets
	now      func() time.Time
	stopped  chan struct{}
	stop     sync.Once
	mu       sync.Mutex
	followed map[matchmaking.TicketID]*followedTicket
}

type followedTicket struct {
	callers int
	settled chan struct{}
}

func NewTicketWatcher(tickets SettledTickets, now func() time.Time) *TicketWatcher {
	return &TicketWatcher{
		tickets:  tickets,
		now:      now,
		stopped:  make(chan struct{}),
		followed: make(map[matchmaking.TicketID]*followedTicket),
	}
}

func (w *TicketWatcher) Wait(ctx context.Context, id matchmaking.TicketID) {
	ticket := w.follow(id)
	defer w.unfollow(id, ticket)
	select {
	case <-ticket.settled:
	case <-w.stopped:
	case <-ctx.Done():
	}
}

func (w *TicketWatcher) Check(ctx context.Context) error {
	w.mu.Lock()
	ids := slices.Collect(maps.Keys(w.followed))
	w.mu.Unlock()
	if len(ids) == 0 {
		return nil
	}

	ctx, cancel := context.WithTimeout(ctx, databaseTimeout)
	defer cancel()
	settled, err := w.tickets.ListSettledTickets(ctx, ids, w.now())
	if err != nil {
		return fmt.Errorf("list settled tickets: %w", err)
	}

	w.mu.Lock()
	defer w.mu.Unlock()
	for _, id := range settled {
		if ticket, isFollowed := w.followed[id]; isFollowed {
			close(ticket.settled)
			delete(w.followed, id)
		}
	}
	return nil
}

func (w *TicketWatcher) Stop() {
	w.stop.Do(func() { close(w.stopped) })
}

func (w *TicketWatcher) follow(id matchmaking.TicketID) *followedTicket {
	w.mu.Lock()
	defer w.mu.Unlock()
	ticket, isFollowed := w.followed[id]
	if !isFollowed {
		ticket = &followedTicket{settled: make(chan struct{})}
		w.followed[id] = ticket
	}
	ticket.callers++
	return ticket
}

func (w *TicketWatcher) unfollow(id matchmaking.TicketID, ticket *followedTicket) {
	w.mu.Lock()
	defer w.mu.Unlock()
	ticket.callers--
	if ticket.callers == 0 && w.followed[id] == ticket {
		delete(w.followed, id)
	}
}
