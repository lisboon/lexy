package simulation

import (
	"errors"
	"maps"
	"math"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/lisboon/lexy/internal/matchmaking"
)

const (
	day                = 24 * time.Hour
	maxGroupsPerMinute = 10_000
)

var (
	ErrInvalidArrivals  = errors.New("simulation: groups per minute must be above zero and up to 10,000, with the quietest not above the busiest")
	ErrInvalidWeights   = errors.New("simulation: weights must not be negative and must total more than zero")
	ErrInvalidRange     = errors.New("simulation: range must have a minimum not above its maximum")
	ErrInvalidDeviation = errors.New("simulation: deviation must not be negative")
)

type Players struct {
	Arrivals   Arrivals
	GroupSizes Weights[int]
	Signals    map[matchmaking.Signal]Distribution
	Locations  map[string]Location
}

type Location struct {
	Weight    float64
	Latencies map[matchmaking.Region]int
}

type Arrivals struct {
	Quietest float64
	Busiest  float64
}

type Distribution interface {
	draw(random *rand.Rand) float64
	validate() error
}

type Normal struct {
	Average   float64
	Deviation float64
}

type Uniform struct {
	Min float64
	Max float64
}

type Weights[V int | float64 | string] map[V]float64

func (p Players) validate() error {
	if err := errors.Join(p.Arrivals.validate(), p.GroupSizes.validate()); err != nil {
		return err
	}
	for _, distribution := range p.Signals {
		if err := distribution.validate(); err != nil {
			return err
		}
	}
	if len(p.Locations) == 0 {
		return nil
	}
	return p.locationWeights().validate()
}

func (p Players) locationWeights() Weights[string] {
	weights := make(Weights[string], len(p.Locations))
	for name, location := range p.Locations {
		weights[name] = location.Weight
	}
	return weights
}

func (p Players) signalNames() []matchmaking.Signal {
	return slices.Sorted(maps.Keys(p.Signals))
}

func (a Arrivals) validate() error {
	if !(a.Quietest > 0 && a.Quietest <= a.Busiest && a.Busiest <= maxGroupsPerMinute) {
		return ErrInvalidArrivals
	}
	return nil
}

func (a Arrivals) after(elapsed time.Duration, random *rand.Rand) time.Duration {
	middle := math.Sqrt(a.Quietest * a.Busiest)
	hour := math.Sin(2 * math.Pi * elapsed.Hours() / day.Hours())
	perMinute := middle * math.Pow(a.Busiest/middle, hour)
	return time.Duration(random.ExpFloat64() / perMinute * float64(time.Minute))
}

func (n Normal) draw(random *rand.Rand) float64 {
	return n.Average + n.Deviation*random.NormFloat64()
}

func (n Normal) validate() error {
	if !(n.Deviation >= 0) {
		return ErrInvalidDeviation
	}
	return nil
}

func (u Uniform) draw(random *rand.Rand) float64 {
	return u.Min + (u.Max-u.Min)*random.Float64()
}

func (u Uniform) validate() error {
	if !(u.Min <= u.Max) {
		return ErrInvalidRange
	}
	return nil
}

func (w Weights[V]) draw(random *rand.Rand) V {
	values := slices.Sorted(maps.Keys(w))
	left := random.Float64() * w.total()
	last := len(values) - 1
	for _, value := range values[:last] {
		left -= w[value]
		if left < 0 {
			return value
		}
	}
	return values[last]
}

func (w Weights[V]) validate() error {
	for _, weight := range w {
		if !(weight >= 0) {
			return ErrInvalidWeights
		}
	}
	if !(w.total() > 0) {
		return ErrInvalidWeights
	}
	return nil
}

func (w Weights[V]) total() float64 {
	var total float64
	for _, value := range slices.Sorted(maps.Keys(w)) {
		total += w[value]
	}
	return total
}
