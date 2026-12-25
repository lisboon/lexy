package application

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/lisboon/lexy/internal/matchmaking"
)

const MaxWait = 30 * time.Second

var (
	ErrInvalidWait   = errors.New("matchmaking: wait must be between 0 and 30 seconds")
	ErrMatchNotReady = errors.New("matchmaking: match still waits for a game server")
)

type TicketReader interface {
	FindTicket(ctx context.Context, id matchmaking.TicketID) (*matchmaking.Ticket, error)
	FindMatch(ctx context.Context, id matchmaking.TicketID) (Match, error)
}

type Match struct {
	ID      matchmaking.MatchID
	Region  matchmaking.Region
	Address string
	Port    int32
	Teams   [][]matchmaking.PlayerID
}

type TicketProgress struct {
	Status matchmaking.Status
	Match  Match
}

type GetTicketHandler struct {
	reader  TicketReader
	watcher *TicketWatcher
	now     func() time.Time
}

func NewGetTicketHandler(reader TicketReader, watcher *TicketWatcher, now func() time.Time) *GetTicketHandler {
	return &GetTicketHandler{reader: reader, watcher: watcher, now: now}
}

func (h *GetTicketHandler) Handle(ctx context.Context, id string, wait time.Duration) (TicketProgress, error) {
	ticketID, err := matchmaking.NewTicketID(id)
	if err != nil {
		return TicketProgress{}, err
	}
	if wait < 0 || wait > MaxWait {
		return TicketProgress{}, ErrInvalidWait
	}

	progress, err := h.read(ctx, ticketID)
	if err != nil || wait == 0 || progress.Status != matchmaking.StatusWaiting {
		return progress, err
	}
	waitCtx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	h.watcher.Wait(waitCtx, ticketID)
	return h.read(ctx, ticketID)
}

func (h *GetTicketHandler) read(ctx context.Context, id matchmaking.TicketID) (TicketProgress, error) {
	ctx, cancel := context.WithTimeout(ctx, databaseTimeout)
	defer cancel()
	ticket, err := h.reader.FindTicket(ctx, id)
	if err != nil {
		return TicketProgress{}, fmt.Errorf("find ticket: %w", err)
	}
	progress := TicketProgress{Status: ticket.Status(h.now())}
	if progress.Status != matchmaking.StatusMatched {
		return progress, nil
	}
	progress.Match, err = h.reader.FindMatch(ctx, id)
	if errors.Is(err, ErrMatchNotReady) {
		return TicketProgress{Status: matchmaking.StatusWaiting}, nil
	}
	if err != nil {
		return TicketProgress{}, fmt.Errorf("find match: %w", err)
	}
	return progress, nil
}
