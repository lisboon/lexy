package matchmaking

import (
	"cmp"
	"slices"
	"time"
)

const maxLatency = 10_000

type Region string

const anyRegion Region = ""

type Regions struct {
	Names []Region
	Ideal int
	Limit int
}

func (r Regions) isValid() bool {
	if len(r.Names) == 0 {
		return r.Ideal == 0 && r.Limit == 0
	}
	for i, region := range r.Names {
		if !isToken(string(region)) || slices.Contains(r.Names[:i], region) {
			return false
		}
	}
	return r.Ideal > 0 && r.Limit >= r.Ideal
}

func (q Queue) latencies(sent map[Region]int) (map[Region]int, error) {
	if len(q.regions.Names) == 0 {
		return nil, nil
	}
	used := make(map[Region]int)
	for _, region := range q.regions.Names {
		latency, measured := sent[region]
		if !measured {
			continue
		}
		if latency < 0 || latency > maxLatency {
			return nil, ErrInvalidLatency
		}
		used[region] = latency
	}
	if len(used) == 0 {
		return nil, ErrMissingLatency
	}
	return used, nil
}

func (q Queue) WithFullRegions(regions []Region) Queue {
	q.full = regions
	return q
}

func (q Queue) Regions() []Region {
	if len(q.regions.Names) == 0 {
		return []Region{anyRegion}
	}
	return slices.Clone(q.regions.Names)
}

func (q Queue) regionsOf(ticket *Ticket, now time.Time) []Region {
	return slices.DeleteFunc(q.acceptedRegions(ticket, now), func(region Region) bool {
		return slices.Contains(q.full, region)
	})
}

func (q Queue) acceptedRegions(ticket *Ticket, now time.Time) []Region {
	if len(q.regions.Names) == 0 {
		return []Region{anyRegion}
	}
	accepted := q.regions.Ideal
	if q.isOverdue(ticket, now) {
		accepted = q.regions.Limit
	}
	regions := slices.DeleteFunc(slices.Clone(q.regions.Names), func(region Region) bool {
		_, measured := ticket.latencies[region]
		return !measured
	})
	slices.SortStableFunc(regions, func(a, b Region) int {
		return cmp.Compare(ticket.latencies[a], ticket.latencies[b])
	})
	return slices.DeleteFunc(regions, func(region Region) bool {
		return ticket.latencies[region] > max(accepted, ticket.latencies[regions[0]])
	})
}
