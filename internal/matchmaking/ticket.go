package matchmaking

import (
	"slices"
	"time"
)

type Status int

const (
	StatusWaiting Status = iota
	StatusMatched
	StatusCancelled
	StatusExpired
)

type Ticket struct {
	id        TicketID
	queue     QueueName
	players   []PlayerID
	signals   map[Signal]float64
	status    Status
	createdAt time.Time
	expiresAt time.Time
}

func (t *Ticket) ID() TicketID {
	return t.id
}

func (t *Ticket) Players() []PlayerID {
	return slices.Clone(t.players)
}

func (t *Ticket) CreatedAt() time.Time {
	return t.createdAt
}

func (t *Ticket) Status(now time.Time) Status {
	if t.status == StatusWaiting && !now.Before(t.expiresAt) {
		return StatusExpired
	}
	return t.status
}

func (t *Ticket) Cancel(now time.Time) error {
	switch t.Status(now) {
	case StatusMatched:
		return ErrTicketMatched
	case StatusExpired:
		return ErrTicketExpired
	}
	t.status = StatusCancelled
	return nil
}
