package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/lisboon/lexy/internal/matchmaking"
	"github.com/lisboon/lexy/internal/matchmaking/simulation"
)

const (
	seed          = 1
	anyDifference = 1e9
)

type scenario struct {
	name   string
	queue  matchmaking.Queue
	report *simulation.Report
}

func scenarios(configured matchmaking.Rules) []*scenario {
	var all []*scenario
	add := func(name string, changed matchmaking.Rules) {
		if queue, err := matchmaking.NewQueue(changed); err == nil {
			all = append(all, &scenario{name: name, queue: queue})
		}
	}
	add("As configured", configured)
	if configured.Patience > 0 {
		half, double := configured, configured
		half.Patience /= 2
		double.Patience *= 2
		add(fmt.Sprintf("Patience of %s", half.Patience), half)
		add(fmt.Sprintf("Patience of %s", double.Patience), double)
	}
	for i, goal := range configured.Goals {
		without := configured
		without.Goals = slices.Clone(configured.Goals)
		without.Goals[i].Ideal, without.Goals[i].Limit = anyDifference, matchmaking.NoLimit
		add(fmt.Sprintf("Without %s", describe(goal)), without)
	}
	if len(configured.Regions.Names) > 0 {
		nearest := configured
		nearest.Regions.Ideal, nearest.Regions.Limit = 1, 1
		add("Only the nearest region", nearest)
	}
	return all
}

func simulate(ctx context.Context, all []*scenario, goals []matchmaking.Goal, players simulation.Players) error {
	errs := make([]error, len(all))
	var running sync.WaitGroup
	for i, scenario := range all {
		running.Go(func() {
			errs[i] = scenario.run(ctx, goals, players)
		})
	}
	running.Wait()
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *scenario) run(ctx context.Context, goals []matchmaking.Goal, players simulation.Players) error {
	report, err := simulation.Day(ctx, s.queue, goals, players, seed)
	if errors.Is(err, context.DeadlineExceeded) {
		return nil
	}
	s.report = report
	return err
}

func describe(goal matchmaking.Goal) string {
	if goal.Measure == matchmaking.MeasureBalance {
		return fmt.Sprintf("%s balance", goal.Signal)
	}
	return fmt.Sprintf("%s spread", goal.Signal)
}
