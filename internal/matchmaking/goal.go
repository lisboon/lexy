package matchmaking

import "math"

const (
	NoLimit        = math.MaxFloat64
	maxValue       = 1e9
	roundingMargin = 1 + 1e-9
)

type Signal string

type Measure int

const (
	MeasureSpread Measure = iota
	MeasureBalance
)

type Goal struct {
	Signal     Signal
	Measure    Measure
	Ideal      float64
	Limit      float64
	GroupBonus map[int]float64
}

func (g Goal) difference(match Match) float64 {
	if g.Measure == MeasureBalance {
		_, _, difference := g.compare(match.Teams)
		return difference
	}
	values := noExtremes
	for _, team := range match.Teams {
		for _, ticket := range team {
			values = values.with(ticket.signals[g.Signal])
		}
	}
	return values.difference()
}

func (g Goal) IsIdeal(match Match) bool {
	return g.difference(match) <= g.accepted(false)
}

func (g Goal) isValid(maxGroup int) bool {
	if !isToken(string(g.Signal)) || g.Measure < MeasureSpread || g.Measure > MeasureBalance {
		return false
	}
	if !isValue(g.Ideal) || g.Ideal <= 0 {
		return false
	}
	if g.Limit < g.Ideal || g.Limit != NoLimit && !isValue(g.Limit) {
		return false
	}
	for size, bonus := range g.GroupBonus {
		if g.Measure != MeasureBalance || size < 1 || size > maxGroup || !isValue(bonus) {
			return false
		}
	}
	return true
}

func (g Goal) repeats(other Goal) bool {
	return g.Signal == other.Signal && g.Measure == other.Measure
}

func (g Goal) accepted(overdue bool) float64 {
	if overdue {
		return g.Limit * roundingMargin
	}
	return g.Ideal * roundingMargin
}

func (g Goal) compare(teams []Team) (strongest, weakest int, difference float64) {
	highest, lowest := math.Inf(-1), math.Inf(1)
	for i, team := range teams {
		strength := g.strength(team)
		if strength > highest {
			strongest, highest = i, strength
		}
		if strength < lowest {
			weakest, lowest = i, strength
		}
	}
	return strongest, weakest, highest - lowest
}

func (g Goal) strength(team Team) float64 {
	var total float64
	var players int
	for _, ticket := range team {
		size := len(ticket.players)
		total += float64(size) * (ticket.signals[g.Signal] + g.GroupBonus[size])
		players += size
	}
	return total / float64(players)
}

func isValue(value float64) bool {
	return math.Abs(value) <= maxValue
}

type extremes struct {
	highest float64
	lowest  float64
}

var noExtremes = extremes{math.Inf(-1), math.Inf(1)}

func (e extremes) with(value float64) extremes {
	return extremes{max(e.highest, value), min(e.lowest, value)}
}

func (e extremes) difference() float64 {
	return e.highest - e.lowest
}
