package simulation

import (
	"maps"
	"slices"
	"time"

	"github.com/lisboon/lexy/internal/matchmaking"
)

type Report struct {
	Matches      int
	IdealMatches int
	IdealByGoal  []int

	goals   []matchmaking.Goal
	waits   map[int][]time.Duration
	expired map[int]int
}

type Wait struct {
	Players      int
	Average      time.Duration
	Longest      time.Duration
	NeverMatched int
}

func newReport(goals []matchmaking.Goal) *Report {
	return &Report{
		IdealByGoal: make([]int, len(goals)),
		goals:       goals,
		waits:       make(map[int][]time.Duration),
		expired:     make(map[int]int),
	}
}

func (r *Report) GroupSizes() []int {
	sizes := make(map[int]struct{})
	for size := range r.waits {
		sizes[size] = struct{}{}
	}
	for size := range r.expired {
		sizes[size] = struct{}{}
	}
	return slices.Sorted(maps.Keys(sizes))
}

func (r *Report) Wait(groupSizes ...int) Wait {
	var waits []time.Duration
	var total time.Duration
	var neverMatched int
	for _, size := range groupSizes {
		neverMatched += size * r.expired[size]
		for _, wait := range r.waits[size] {
			waits = append(waits, slices.Repeat([]time.Duration{wait}, size)...)
			total += time.Duration(size) * wait
		}
	}
	result := Wait{Players: len(waits) + neverMatched, NeverMatched: neverMatched}
	if len(waits) > 0 {
		slices.Sort(waits)
		result.Average = total / time.Duration(len(waits))
		result.Longest = waits[len(waits)*95/100]
	}
	return result
}

func (r *Report) addMatch(match matchmaking.Match, now time.Time) {
	r.Matches++
	isIdeal := true
	for i, goal := range r.goals {
		if goal.IsIdeal(match) {
			r.IdealByGoal[i]++
		} else {
			isIdeal = false
		}
	}
	if isIdeal {
		r.IdealMatches++
	}
	for _, team := range match.Teams {
		for _, ticket := range team {
			size := len(ticket.Players())
			r.waits[size] = append(r.waits[size], now.Sub(ticket.CreatedAt()))
		}
	}
}

func (r *Report) addExpired(ticket *matchmaking.Ticket) {
	r.expired[len(ticket.Players())]++
}

func (r *Report) isHopeless() bool {
	var groups int
	for _, expired := range r.expired {
		groups += expired
	}
	return r.Matches == 0 && groups >= hopelessGroups
}
