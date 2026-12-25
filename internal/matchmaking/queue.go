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
	Regions        Regions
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
	regions        Regions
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
		regions:        rules.Regions,
	}
	queue.regions.Names = slices.Clone(rules.Regions.Names)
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
	if !r.Regions.isValid() {
		return ErrInvalidRegions
	}
	return nil
}

func (q Queue) Name() QueueName {
	return q.name
}

func (q Queue) NewTicket(request TicketRequest, now time.Time) (*Ticket, error) {
	if !isToken(string(request.ID)) {
		return nil, ErrInvalidTicketID
	}
	if len(request.Players) == 0 || len(request.Players) > q.teamSize.Max {
		return nil, ErrInvalidGroup
	}
	seen := make(map[PlayerID]struct{}, len(request.Players))
	for _, player := range request.Players {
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
		value, sent := request.Signals[goal.Signal]
		if !sent {
			return nil, ErrMissingSignal
		}
		if !isValue(value) {
			return nil, ErrInvalidSignal
		}
		used[goal.Signal] = value
	}
	latencies, err := q.latencies(request.Latencies)
	if err != nil {
		return nil, err
	}
	return &Ticket{
		id:        request.ID,
		queue:     q.name,
		players:   slices.Clone(request.Players),
		signals:   used,
		latencies: latencies,
		createdAt: now,
		expiresAt: now.Add(q.ticketLifetime),
	}, nil
}

func (r Range) isWithin(limit int) bool {
	return r.Min >= 1 && r.Min <= r.Max && r.Max <= limit
}
