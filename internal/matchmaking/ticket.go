package matchmaking

import (
	"maps"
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
	latencies map[Region]int
	status    Status
	createdAt time.Time
	expiresAt time.Time
}

type TicketRequest struct {
	ID        TicketID
	Players   []PlayerID
	Signals   map[Signal]float64
	Latencies map[Region]int
}

type TicketRecord struct {
	ID        TicketID
	Queue     QueueName
	Players   []PlayerID
	Signals   map[Signal]float64
	Latencies map[Region]int
	Status    Status
	CreatedAt time.Time
	ExpiresAt time.Time
}

func RestoreTicket(record TicketRecord) *Ticket {
	return &Ticket{
		id:        record.ID,
		queue:     record.Queue,
		players:   slices.Clone(record.Players),
		signals:   maps.Clone(record.Signals),
		latencies: maps.Clone(record.Latencies),
		status:    record.Status,
		createdAt: record.CreatedAt,
		expiresAt: record.ExpiresAt,
	}
}

func (t *Ticket) Record() TicketRecord {
	return TicketRecord{
		ID:        t.id,
		Queue:     t.queue,
		Players:   slices.Clone(t.players),
		Signals:   maps.Clone(t.signals),
		Latencies: maps.Clone(t.latencies),
		Status:    t.status,
		CreatedAt: t.createdAt,
		ExpiresAt: t.expiresAt,
	}
}

func (t *Ticket) ID() TicketID {
	return t.id
}

func (t *Ticket) Players() []PlayerID {
	return slices.Clone(t.players)
}

func (t *Ticket) Latency(region Region) int {
	return t.latencies[region]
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

func (t *Ticket) Repeats(other *Ticket) bool {
	return t.id == other.id && t.queue == other.queue && slices.Equal(t.players, other.players) &&
		maps.Equal(t.signals, other.signals) && maps.Equal(t.latencies, other.latencies)
}
