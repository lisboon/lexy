package matchmaking

import (
	"math/bits"
	"slices"
)

type pool struct {
	tickets      []*Ticket
	bySize       [][]int
	taken        []int
	largestFirst bool
}

func newPool(tickets []*Ticket, maxSize int, largestFirst bool) *pool {
	p := &pool{
		tickets:      tickets,
		bySize:       make([][]int, maxSize+1),
		taken:        make([]int, maxSize+1),
		largestFirst: largestFirst,
	}
	for i, ticket := range tickets {
		size := len(ticket.players)
		p.bySize[size] = append(p.bySize[size], i)
	}
	return p
}

func (p *pool) rest() []*Ticket {
	var tickets []*Ticket
	for size, positions := range p.bySize {
		for _, position := range positions[p.taken[size]:] {
			tickets = append(tickets, p.tickets[position])
		}
	}
	return tickets
}

func (p *pool) takeTeam(size Range, fill int, canStart func(*Ticket) bool) Team {
	for _, first := range p.sizesInOrder(size.Max) {
		if !canStart(p.oldest(first)) {
			continue
		}
		ticket := p.take(first)
		rest := bits.Len64(p.reachableSums(max(fill-first, 0))) - 1
		if first+rest >= size.Min {
			return append(Team{ticket}, p.takeExactly(rest)...)
		}
		p.putBack(first)
	}
	return nil
}

func (p *pool) takeExactly(players int) []*Ticket {
	var tickets []*Ticket
	for players > 0 {
		for _, size := range p.sizesInOrder(players) {
			ticket := p.take(size)
			rest := players - size
			if p.reachableSums(rest)>>rest == 1 {
				tickets = append(tickets, ticket)
				players = rest
				break
			}
			p.putBack(size)
		}
	}
	return tickets
}

func (p *pool) reachableSums(limit int) uint64 {
	reachable := uint64(1)
	for size := 1; size <= limit; size++ {
		for range min(p.left(size), limit/size) {
			reachable |= reachable << size
		}
	}
	return reachable & (1<<(limit+1) - 1)
}

func (p *pool) sizesInOrder(maxSize int) []int {
	var sizes []int
	for size := 1; size <= maxSize; size++ {
		if p.left(size) > 0 {
			sizes = append(sizes, size)
		}
	}
	slices.SortFunc(sizes, func(a, b int) int {
		if p.largestFirst {
			return b - a
		}
		return p.bySize[a][p.taken[a]] - p.bySize[b][p.taken[b]]
	})
	return sizes
}

func (p *pool) left(size int) int {
	return len(p.bySize[size]) - p.taken[size]
}

func (p *pool) oldest(size int) *Ticket {
	return p.tickets[p.bySize[size][p.taken[size]]]
}

func (p *pool) take(size int) *Ticket {
	ticket := p.oldest(size)
	p.taken[size]++
	return ticket
}

func (p *pool) putBack(size int) {
	p.taken[size]--
}
