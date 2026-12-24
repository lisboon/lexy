package application

import (
	"context"
	"fmt"
	"time"

	"github.com/lisboon/lexy/internal/matchmaking"
)

type TicketReader interface {
	FindTicket(ctx context.Context, id matchmaking.TicketID) (*matchmaking.Ticket, error)
	FindMatch(ctx context.Context, id matchmaking.TicketID) (Match, error)
}

type Match struct {
	ID    matchmaking.MatchID
	Teams [][]matchmaking.PlayerID
}

type TicketProgress struct {
	Status matchmaking.Status
	Match  Match
}

type GetTicketHandler struct {
	reader TicketReader
	now    func() time.Time
}

func NewGetTicketHandler(reader TicketReader, now func() time.Time) *GetTicketHandler {
	return &GetTicketHandler{reader: reader, now: now}
}

func (h *GetTicketHandler) Handle(ctx context.Context, id string) (TicketProgress, error) {
	ticketID, err := matchmaking.NewTicketID(id)
	if err != nil {
		return TicketProgress{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, databaseTimeout)
	defer cancel()
	ticket, err := h.reader.FindTicket(ctx, ticketID)
	if err != nil {
		return TicketProgress{}, fmt.Errorf("find ticket: %w", err)
	}
	progress := TicketProgress{Status: ticket.Status(h.now())}
	if progress.Status != matchmaking.StatusMatched {
		return progress, nil
	}
	progress.Match, err = h.reader.FindMatch(ctx, ticketID)
	if err != nil {
		return TicketProgress{}, fmt.Errorf("find match: %w", err)
	}
	return progress, nil
}
