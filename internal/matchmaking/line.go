package matchmaking

import (
	"cmp"
	"iter"
	"math"
	"slices"
)

type line struct {
	signal    Signal
	tickets   []*Ticket
	positions map[*Ticket]int
	nextAbove []int
	nextBelow []int
}

func newLine(byArrival []*Ticket, signal Signal) *line {
	l := &line{
		signal:    signal,
		tickets:   slices.Clone(byArrival),
		positions: make(map[*Ticket]int, len(byArrival)),
		nextAbove: make([]int, len(byArrival)+1),
		nextBelow: make([]int, len(byArrival)+1),
	}
	slices.SortStableFunc(l.tickets, func(a, b *Ticket) int {
		return cmp.Compare(a.signals[signal], b.signals[signal])
	})
	for i, ticket := range l.tickets {
		l.positions[ticket] = i
	}
	for i := range l.nextAbove {
		l.nextAbove[i], l.nextBelow[i] = i, i
	}
	return l
}

func (l *line) remove(ticket *Ticket) {
	position := l.positions[ticket]
	l.nextAbove[position] = position + 1
	l.nextBelow[position+1] = position
}

func (l *line) nearest(value float64) iter.Seq2[*Ticket, float64] {
	return func(yield func(*Ticket, float64) bool) {
		start, _ := slices.BinarySearchFunc(l.tickets, value, func(ticket *Ticket, value float64) int {
			return cmp.Compare(ticket.signals[l.signal], value)
		})
		above, below := firstLeft(l.nextAbove, start), firstLeft(l.nextBelow, start)-1
		for above < len(l.tickets) || below >= 0 {
			up, down := l.distance(above, value), l.distance(below, value)
			position := above
			if up <= down {
				above = firstLeft(l.nextAbove, above+1)
			} else {
				position = below
				below = firstLeft(l.nextBelow, below) - 1
			}
			if !yield(l.tickets[position], min(up, down)) {
				return
			}
		}
	}
}

func (l *line) distance(position int, value float64) float64 {
	if position < 0 || position >= len(l.tickets) {
		return math.Inf(1)
	}
	return math.Abs(l.tickets[position].signals[l.signal] - value)
}

func firstLeft(links []int, i int) int {
	for links[i] != i {
		links[i] = links[links[i]]
		i = links[i]
	}
	return i
}
