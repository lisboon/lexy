package matchmaking

import (
	"slices"
	"time"
)

type Team []*Ticket

type Match struct {
	Teams []Team
}

func (q Queue) FormMatches(tickets []*Ticket, now time.Time) []Match {
	waiting := q.waiting(tickets, now)
	pool := newPool(waiting, q.teamSize.Max)
	var matches []Match
	for {
		match, ok := q.formFull(pool)
		if !ok {
			match, ok = q.formPartial(pool, now)
		}
		if !ok {
			return matches
		}
		for _, team := range match.Teams {
			for _, ticket := range team {
				ticket.status = StatusMatched
			}
		}
		matches = append(matches, match)
	}
}

func (q Queue) waiting(tickets []*Ticket, now time.Time) []*Ticket {
	waiting := make([]*Ticket, 0, len(tickets))
	for _, ticket := range tickets {
		if ticket.queue == q.name && ticket.Status(now) == StatusWaiting && len(ticket.players) <= q.teamSize.Max {
			waiting = append(waiting, ticket)
		}
	}
	slices.SortStableFunc(waiting, func(a, b *Ticket) int {
		return a.createdAt.Compare(b.createdAt)
	})
	return waiting
}

func (q Queue) formFull(pool *pool) (Match, bool) {
	full := Range{Min: q.teamSize.Max, Max: q.teamSize.Max}
	return q.form(pool, q.teams.Max, full, func(*Ticket) bool { return true })
}

func (q Queue) formPartial(pool *pool, now time.Time) (Match, bool) {
	return q.form(pool, q.teams.Min, q.teamSize, func(first *Ticket) bool {
		return now.Sub(first.createdAt) >= q.fillWait
	})
}

func (q Queue) form(pool *pool, minTeams int, teamSize Range, canStart func(*Ticket) bool) (Match, bool) {
	start := pool.position()
	var teams []Team
	for len(teams) < q.teams.Max {
		team := pool.takeTeam(teamSize, func(first *Ticket) bool {
			return len(teams) > 0 || canStart(first)
		})
		if team == nil {
			break
		}
		teams = append(teams, team)
	}
	if len(teams) < minTeams {
		pool.reset(start)
		return Match{}, false
	}
	return Match{Teams: teams}, true
}
