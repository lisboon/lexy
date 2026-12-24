package matchmaking

import (
	"maps"
	"slices"
	"time"
)

const (
	maxTeams          = 100
	maxTeamSize       = 50
	minTicketLifetime = time.Second
	maxTicketLifetime = time.Hour
)

type Range struct {
	Min int
	Max int
}

type Queue struct {
	name           QueueName
	teams          Range
	teamSize       Range
	patience       time.Duration
	ticketLifetime time.Duration
	signal         Signal
	spreads        []Goal
	balances       []Goal
}

func NewQueue(name QueueName, teams, teamSize Range, patience, ticketLifetime time.Duration, goals ...Goal) (Queue, error) {
	if !isToken(string(name)) {
		return Queue{}, ErrInvalidQueueName
	}
	if !teams.isWithin(maxTeams) {
		return Queue{}, ErrInvalidTeams
	}
	if !teamSize.isWithin(maxTeamSize) {
		return Queue{}, ErrInvalidTeamSize
	}
	if ticketLifetime < minTicketLifetime || ticketLifetime > maxTicketLifetime {
		return Queue{}, ErrInvalidTicketLifetime
	}
	if patience < 0 || patience >= ticketLifetime {
		return Queue{}, ErrInvalidPatience
	}
	queue := Queue{
		name:           name,
		teams:          teams,
		teamSize:       teamSize,
		patience:       patience,
		ticketLifetime: ticketLifetime,
	}
	for i, goal := range goals {
		if !goal.isValid(teamSize.Max) || slices.ContainsFunc(goals[:i], goal.repeats) {
			return Queue{}, ErrInvalidGoal
		}
		if i == 0 {
			queue.signal = goal.Signal
		}
		goal.GroupBonus = maps.Clone(goal.GroupBonus)
		if goal.Measure == MeasureSpread {
			queue.spreads = append(queue.spreads, goal)
		} else {
			queue.balances = append(queue.balances, goal)
		}
	}
	return queue, nil
}

func (q Queue) NewTicket(id TicketID, players []PlayerID, signals map[Signal]float64, now time.Time) (*Ticket, error) {
	if !isToken(string(id)) {
		return nil, ErrInvalidTicketID
	}
	if len(players) == 0 || len(players) > q.teamSize.Max {
		return nil, ErrInvalidGroup
	}
	seen := make(map[PlayerID]struct{}, len(players))
	for _, player := range players {
		if !isToken(string(player)) {
			return nil, ErrInvalidPlayerID
		}
		if _, repeated := seen[player]; repeated {
			return nil, ErrInvalidGroup
		}
		seen[player] = struct{}{}
	}
	for _, goal := range slices.Concat(q.spreads, q.balances) {
		if _, sent := signals[goal.Signal]; !sent {
			return nil, ErrMissingSignal
		}
	}
	for _, value := range signals {
		if !isValue(value) {
			return nil, ErrInvalidSignal
		}
	}
	return &Ticket{
		id:        id,
		queue:     q.name,
		players:   slices.Clone(players),
		signals:   maps.Clone(signals),
		createdAt: now,
		expiresAt: now.Add(q.ticketLifetime),
	}, nil
}

func (r Range) isWithin(limit int) bool {
	return r.Min >= 1 && r.Min <= r.Max && r.Max <= limit
}
