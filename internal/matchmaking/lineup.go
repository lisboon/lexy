package matchmaking

import (
	"math"
	"slices"
)

type lineup struct {
	first *Ticket
	teams []Team
	spare []*Ticket
	goals []Goal
}

func (l *lineup) settle(overdue bool, minTeams int) []Team {
	for len(l.teams) >= minTeams {
		for l.improve() {
		}
		if l.meets(overdue) {
			return l.teams
		}
		l.dropOutlier()
	}
	return nil
}

func (l *lineup) meets(overdue bool) bool {
	for _, goal := range l.goals {
		if _, _, difference := goal.compare(l.teams); difference > goal.accepted(overdue) {
			return false
		}
	}
	return true
}

func (l *lineup) improve() bool {
	strong, weak, best := l.worst()
	if strong == weak {
		return false
	}
	strongest, weakest := l.teams[strong], l.teams[weak]
	others := l.extremesWithout(strong, weak)
	var from, to **Ticket
	try := func(a, b **Ticket) {
		*a, *b = *b, *a
		if imbalance := l.imbalance(others, strongest, weakest); imbalance < best {
			best, from, to = imbalance, a, b
		}
		*a, *b = *b, *a
	}
	eachSwap(strongest, weakest, nil, try)
	eachSwap(strongest, l.spare, l.first, try)
	eachSwap(weakest, l.spare, l.first, try)
	if from == nil {
		return false
	}
	*from, *to = *to, *from
	return true
}

func (l *lineup) extremesWithout(strong, weak int) []extremes {
	others := make([]extremes, len(l.goals))
	for i, goal := range l.goals {
		others[i] = noExtremes
		for j, team := range l.teams {
			if j != strong && j != weak {
				others[i] = others[i].with(goal.strength(team))
			}
		}
	}
	return others
}

func (l *lineup) imbalance(others []extremes, strongest, weakest Team) float64 {
	var imbalance float64
	for i, goal := range l.goals {
		all := others[i].with(goal.strength(strongest)).with(goal.strength(weakest))
		imbalance = max(imbalance, all.difference()/goal.Ideal)
	}
	return imbalance
}

func eachSwap(a, b []*Ticket, fixed *Ticket, try func(a, b **Ticket)) {
	for i := range a {
		for j := range b {
			if a[i] != fixed && len(a[i].players) == len(b[j].players) {
				try(&a[i], &b[j])
			}
		}
	}
}

func (l *lineup) worst() (strongest, weakest int, imbalance float64) {
	imbalance = -1
	for _, goal := range l.goals {
		strong, weak, difference := goal.compare(l.teams)
		if difference/goal.Ideal > imbalance {
			strongest, weakest, imbalance = strong, weak, difference/goal.Ideal
		}
	}
	return strongest, weakest, imbalance
}

func (l *lineup) dropOutlier() {
	home := l.teams[slices.IndexFunc(l.teams, func(team Team) bool { return slices.Contains(team, l.first) })]
	var outlier int
	var farthest float64
	for i, team := range l.teams {
		for _, goal := range l.goals {
			distance := math.Abs(goal.strength(team)-goal.strength(home)) / goal.Ideal
			if distance > farthest {
				outlier, farthest = i, distance
			}
		}
	}
	l.spare = append(l.spare, l.teams[outlier]...)
	l.teams = slices.Delete(l.teams, outlier, outlier+1)
}
