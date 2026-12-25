package matchmaking

import (
	"cmp"
	"math"
	"slices"
	"time"
)

const looksPerPlayer = 20

type Team []*Ticket

type Match struct {
	Region Region
	Teams  []Team
}

type candidate struct {
	ticket   *Ticket
	distance float64
}

func (q Queue) FormMatches(tickets []*Ticket, now time.Time) []Match {
	waiting := q.waiting(tickets, now)
	lobby := q.lobby(waiting, now)
	full := Range{Min: q.teamSize.Max, Max: q.teamSize.Max}
	matches := q.formAll(waiting, lobby, now, q.teams.Max, full)
	if q.teams.Min == q.teams.Max && q.teamSize.Min == q.teamSize.Max {
		return matches
	}
	overdue := slices.DeleteFunc(waiting, func(ticket *Ticket) bool {
		return !q.isOverdue(ticket, now)
	})
	return append(matches, q.formAll(overdue, lobby, now, q.teams.Min, q.teamSize)...)
}

func (q Queue) formAll(waiting []*Ticket, lobby *lobby, now time.Time, minTeams int, teamSize Range) []Match {
	var matches []Match
	for _, first := range waiting {
		if first.status != StatusWaiting {
			continue
		}
		match, formed := q.formMatch(first, lobby, q.isOverdue(first, now), minTeams, teamSize)
		if !formed {
			continue
		}
		for _, ticket := range slices.Concat(match.Teams...) {
			ticket.status = StatusMatched
			lobby.remove(ticket)
		}
		matches = append(matches, match)
	}
	return matches
}

func (q Queue) formMatch(first *Ticket, lobby *lobby, overdue bool, minTeams int, teamSize Range) (Match, bool) {
	for _, region := range lobby.regionsOf(first) {
		tickets := append([]*Ticket{first}, q.candidates(first, lobby.lines[region], overdue)...)
		if teams := q.form(tickets, overdue, minTeams, teamSize); teams != nil {
			return Match{Region: region, Teams: teams}, true
		}
	}
	return Match{}, false
}

func (q Queue) form(tickets []*Ticket, overdue bool, minTeams int, teamSize Range) []Team {
	for fill := teamSize.Max; fill >= teamSize.Min; fill-- {
		for _, largestFirst := range []bool{false, true} {
			if teams := q.arrange(tickets, teamSize, fill, largestFirst).settle(overdue, minTeams); teams != nil {
				return teams
			}
		}
	}
	return nil
}

func (q Queue) arrange(tickets []*Ticket, teamSize Range, fill int, largestFirst bool) *lineup {
	first := tickets[0]
	pool := newPool(tickets, teamSize.Max, largestFirst)
	var teams []Team
	for len(teams) < q.teams.Max {
		team := pool.takeTeam(teamSize, fill, func(starter *Ticket) bool {
			return len(teams) > 0 || starter == first
		})
		if team == nil {
			break
		}
		teams = append(teams, team)
	}
	return &lineup{first: first, teams: teams, spare: pool.rest(), goals: q.balances}
}

func (q Queue) candidates(first *Ticket, lines []*line, overdue bool) []*Ticket {
	players, reach := q.teams.Max*q.teamSize.Max, q.reach(overdue)
	var found []candidate
	for size, line := range lines {
		missing, looks := players, players*looksPerPlayer
		for ticket, distance := range line.nearest(first.signals[line.signal]) {
			if missing <= 0 || looks == 0 || distance > reach {
				break
			}
			looks--
			if ticket != first && q.isClose(first, ticket, overdue) {
				found = append(found, candidate{ticket, distance})
				missing -= size
			}
		}
	}
	slices.SortStableFunc(found, func(a, b candidate) int {
		return cmp.Or(cmp.Compare(a.distance, b.distance), a.ticket.createdAt.Compare(b.ticket.createdAt))
	})
	tickets := make([]*Ticket, len(found))
	for i, candidate := range found {
		tickets[i] = candidate.ticket
	}
	return tickets
}

func (q Queue) waiting(tickets []*Ticket, now time.Time) []*Ticket {
	waiting := make([]*Ticket, 0, len(tickets))
	for _, ticket := range tickets {
		if ticket.queue == q.name && ticket.Status(now) == StatusWaiting && q.accepts(ticket) {
			waiting = append(waiting, ticket)
		}
	}
	slices.SortStableFunc(waiting, func(a, b *Ticket) int {
		return a.createdAt.Compare(b.createdAt)
	})
	return waiting
}

func (q Queue) lines(waiting []*Ticket) []*line {
	bySize := make([][]*Ticket, q.teamSize.Max+1)
	for _, ticket := range waiting {
		bySize[len(ticket.players)] = append(bySize[len(ticket.players)], ticket)
	}
	lines := make([]*line, len(bySize))
	for size, tickets := range bySize {
		lines[size] = newLine(tickets, q.signal)
	}
	return lines
}

func (q Queue) reach(overdue bool) float64 {
	reach := float64(NoLimit)
	for _, goal := range q.spreads {
		if goal.Signal == q.signal {
			reach = q.reachOf(goal, overdue)
		}
	}
	return reach
}

func (q Queue) reachOf(goal Goal, overdue bool) float64 {
	if q.teams.Max*q.teamSize.Max == 2 {
		return goal.accepted(overdue)
	}
	return goal.accepted(overdue) / 2
}

func (q Queue) isClose(a, b *Ticket, overdue bool) bool {
	for _, goal := range q.spreads {
		if math.Abs(a.signals[goal.Signal]-b.signals[goal.Signal]) > q.reachOf(goal, overdue) {
			return false
		}
	}
	return true
}

func (q Queue) isOverdue(ticket *Ticket, now time.Time) bool {
	return now.Sub(ticket.createdAt) >= q.patience
}

func (q Queue) accepts(ticket *Ticket) bool {
	if len(ticket.players) > q.teamSize.Max {
		return false
	}
	for _, goal := range slices.Concat(q.spreads, q.balances) {
		if _, sent := ticket.signals[goal.Signal]; !sent {
			return false
		}
	}
	return true
}
