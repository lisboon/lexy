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

type Rules struct {
	Name           QueueName
	Teams          Range
	TeamSize       Range
	Patience       time.Duration
	TicketLifetime time.Duration
	Goals          []Goal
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

func NewQueue(rules Rules) (Queue, error) {
	if err := rules.validate(); err != nil {
		return Queue{}, err
	}
	queue := Queue{
		name:           rules.Name,
		teams:          rules.Teams,
		teamSize:       rules.TeamSize,
		patience:       rules.Patience,
		ticketLifetime: rules.TicketLifetime,
	}
	for i, goal := range rules.Goals {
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

func (r Rules) validate() error {
	if !isToken(string(r.Name)) {
		return ErrInvalidQueueName
	}
	if !r.Teams.isWithin(maxTeams) {
		return ErrInvalidTeams
	}
	if !r.TeamSize.isWithin(maxTeamSize) {
		return ErrInvalidTeamSize
	}
	if r.TicketLifetime < minTicketLifetime || r.TicketLifetime > maxTicketLifetime {
		return ErrInvalidTicketLifetime
	}
	if r.Patience < 0 || r.Patience >= r.TicketLifetime {
		return ErrInvalidPatience
	}
	for i, goal := range r.Goals {
		if !goal.isValid(r.TeamSize.Max) || slices.ContainsFunc(r.Goals[:i], goal.repeats) {
			return ErrInvalidGoal
		}
	}
	return nil
}

func (q Queue) Name() QueueName {
	return q.name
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
	used := make(map[Signal]float64)
	for _, goal := range slices.Concat(q.spreads, q.balances) {
		value, sent := signals[goal.Signal]
		if !sent {
			return nil, ErrMissingSignal
		}
		if !isValue(value) {
			return nil, ErrInvalidSignal
		}
		used[goal.Signal] = value
	}
	return &Ticket{
		id:        id,
		queue:     q.name,
		players:   slices.Clone(players),
		signals:   used,
		createdAt: now,
		expiresAt: now.Add(q.ticketLifetime),
	}, nil
}

func (r Range) isWithin(limit int) bool {
	return r.Min >= 1 && r.Min <= r.Max && r.Max <= limit
}
