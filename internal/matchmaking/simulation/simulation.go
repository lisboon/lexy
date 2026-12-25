package simulation

import (
	"context"
	"math/rand/v2"
	"slices"
	"strconv"
	"time"

	"github.com/lisboon/lexy/internal/matchmaking"
)

const (
	round          = time.Second
	hopelessGroups = 1_000
)

func Day(ctx context.Context, queue matchmaking.Queue, goals []matchmaking.Goal, players Players, seed uint64) (*Report, error) {
	if err := players.validate(); err != nil {
		return nil, err
	}
	random := rand.New(rand.NewPCG(seed, seed))
	report := newReport(goals)
	var waiting []*matchmaking.Ticket
	start := time.Unix(0, 0)
	next := players.Arrivals.after(0, random)
	for now := time.Duration(0); now < day && !report.isHopeless(); now += round {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		for ; next <= now; next += players.Arrivals.after(next, random) {
			ticket, err := players.arrive(queue, start.Add(next), random)
			if err != nil {
				return nil, err
			}
			waiting = append(waiting, ticket)
		}
		for _, match := range queue.FormMatches(waiting, start.Add(now)) {
			report.addMatch(match, start.Add(now))
		}
		waiting = slices.DeleteFunc(waiting, func(ticket *matchmaking.Ticket) bool {
			status := ticket.Status(start.Add(now))
			if status == matchmaking.StatusExpired {
				report.addExpired(ticket)
			}
			return status != matchmaking.StatusWaiting
		})
	}
	return report, nil
}

func (p Players) arrive(queue matchmaking.Queue, now time.Time, random *rand.Rand) (*matchmaking.Ticket, error) {
	group := make([]matchmaking.PlayerID, p.GroupSizes.draw(random))
	for i := range group {
		group[i] = matchmaking.PlayerID(strconv.Itoa(i))
	}
	signals := make(map[matchmaking.Signal]float64, len(p.Signals))
	for _, signal := range p.signalNames() {
		signals[signal] = p.Signals[signal].draw(random)
	}
	request := matchmaking.TicketRequest{ID: "simulated", Players: group, Signals: signals}
	if len(p.Locations) > 0 {
		request.Latencies = p.Locations[p.locationWeights().draw(random)].Latencies
	}
	return queue.NewTicket(request, now)
}
