package application

import (
	"context"
	"fmt"
	"time"

	"github.com/lisboon/lexy/internal/matchmaking"
)

type TicketUpdater interface {
	UpdateTicket(ctx context.Context, id matchmaking.TicketID, update func(*matchmaking.Ticket) error) error
}

type CancelTicketHandler struct {
	updater TicketUpdater
	now     func() time.Time
}

func NewCancelTicketHandler(updater TicketUpdater, now func() time.Time) *CancelTicketHandler {
	return &CancelTicketHandler{updater: updater, now: now}
}

func (h *CancelTicketHandler) Handle(ctx context.Context, id string) error {
	ticketID, err := matchmaking.NewTicketID(id)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), databaseTimeout)
	defer cancel()
	err = h.updater.UpdateTicket(ctx, ticketID, func(ticket *matchmaking.Ticket) error {
		return ticket.Cancel(h.now())
	})
	if err != nil {
		return fmt.Errorf("cancel ticket: %w", err)
	}
	return nil
}
