package simulation_test

import (
	"context"
	"errors"
	"math"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/lisboon/lexy/internal/matchmaking"
	"github.com/lisboon/lexy/internal/matchmaking/simulation"
)

type (
	goals   = []matchmaking.Goal
	signals = map[matchmaking.Signal]simulation.Distribution
)

func duel(t *testing.T, goals ...matchmaking.Goal) matchmaking.Queue {
	t.Helper()
	two, solo := matchmaking.Range{Min: 2, Max: 2}, matchmaking.Range{Min: 1, Max: 1}
	queue, err := matchmaking.NewQueue(matchmaking.Rules{
		Name: "duel", Teams: two, TeamSize: solo, Patience: time.Minute, TicketLifetime: 5 * time.Minute, Goals: goals,
	})
	if err != nil {
		t.Fatalf("NewQueue: %v", err)
	}
	return queue
}

func solos(perMinute float64, signals signals) simulation.Players {
	return simulation.Players{
		Arrivals:   simulation.Arrivals{Quietest: perMinute, Busiest: perMinute},
		GroupSizes: simulation.Weights[int]{1: 1},
		Signals:    signals,
	}
}

func simulate(t *testing.T, queue matchmaking.Queue, goals goals, players simulation.Players) *simulation.Report {
	t.Helper()
	report, err := simulation.Day(t.Context(), queue, goals, players, 1)
	if err != nil {
		t.Fatalf("Day: %v", err)
	}
	return report
}

func isAbout(got, want float64) bool {
	return math.Abs(got-want) <= want/20
}

func TestDayFollowsTheArrivals(t *testing.T) {
	tests := []struct {
		name     string
		arrivals simulation.Arrivals
		want     float64
	}{
		{"constant", simulation.Arrivals{Quietest: 10, Busiest: 10}, 14_400},
		{"quiet and busy hours", simulation.Arrivals{Quietest: 1, Busiest: 100}, 40_200},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			players := solos(0, nil)
			players.Arrivals = tt.arrivals

			report := simulate(t, duel(t), nil, players)

			if got := report.Wait(1).Players; !isAbout(float64(got), tt.want) {
				t.Fatalf("players = %d, want about %.0f", got, tt.want)
			}
		})
	}
}

func TestDayMeasuresTheWait(t *testing.T) {
	report := simulate(t, duel(t), nil, solos(1, nil))

	wait := report.Wait(1)

	if got := wait.Average.Seconds(); got < 25 || got > 35 {
		t.Fatalf("average = %.0f s, want about 30: one of the two players waits a minute for the other", got)
	}
	if got := wait.P95.Seconds(); got < 120 || got > 155 {
		t.Fatalf("95%% waited up to %.0f s, want about 138", got)
	}
	if wait.NeverMatched == 0 || wait.NeverMatched > wait.Players/50 {
		t.Fatalf("never matched = %d of %d, want a few", wait.NeverMatched, wait.Players)
	}
}

func coop(t *testing.T, size int) matchmaking.Queue {
	t.Helper()
	one, players := matchmaking.Range{Min: 1, Max: 1}, matchmaking.Range{Min: size, Max: size}
	queue, err := matchmaking.NewQueue(matchmaking.Rules{Name: "co-op", Teams: one, TeamSize: players, TicketLifetime: time.Minute})
	if err != nil {
		t.Fatalf("NewQueue: %v", err)
	}
	return queue
}

func TestDayFormsMatchesEverySecond(t *testing.T) {
	for _, size := range []int{1, 2} {
		players := solos(10, nil)
		players.GroupSizes = simulation.Weights[int]{size: 1}

		wait := simulate(t, coop(t, size), nil, players).Wait(size)

		if !isAbout(wait.Average.Seconds(), 0.5) || wait.P95 > time.Second {
			t.Fatalf("group of %d: average = %v and 95%% up to %v, want about half a second and less than one", size, wait.Average, wait.P95)
		}
	}
}

func TestDayCountsEveryPlayerOfAGroup(t *testing.T) {
	players := solos(10, nil)
	players.GroupSizes = simulation.Weights[int]{1: 2, 2: 1}

	report := simulate(t, coop(t, 3), nil, players)

	solo, duo, everyone := report.Wait(1), report.Wait(2), report.Wait(1, 2)
	if !isAbout(float64(solo.Players), 9_600) || !isAbout(float64(duo.Players), 9_600) {
		t.Fatalf("players = %d alone and %d in duos, want about 9600 of each", solo.Players, duo.Players)
	}
	if everyone.Players != solo.Players+duo.Players {
		t.Fatalf("players = %d, want %d", everyone.Players, solo.Players+duo.Players)
	}
	played := func(wait simulation.Wait) float64 { return float64(wait.Players - wait.NeverMatched) }
	waited := solo.Average.Seconds()*played(solo) + duo.Average.Seconds()*played(duo)
	if want := waited / played(everyone); math.Abs(everyone.Average.Seconds()-want) > 0.001 {
		t.Fatalf("average = %v, want %.3fs", everyone.Average, want)
	}
}

func TestDayCountsGroupsThatNeverMatch(t *testing.T) {
	players := solos(10, nil)
	players.GroupSizes = simulation.Weights[int]{2: 1, 3: 1}

	report := simulate(t, coop(t, 3), nil, players)

	if got := report.GroupSizes(); !slices.Equal(got, []int{2, 3}) {
		t.Fatalf("group sizes = %v, want [2 3]", got)
	}
	if duo := report.Wait(2); duo.NeverMatched != duo.Players || !isAbout(float64(duo.Players), 14_400) {
		t.Fatalf("%d of %d players in duos never matched, want all of about 14400", duo.NeverMatched, duo.Players)
	}
	if trio := report.Wait(3); trio.NeverMatched != 0 {
		t.Fatalf("%d players in trios never matched, want none", trio.NeverMatched)
	}
}

func TestDayDrawsTheSignals(t *testing.T) {
	within := func(ideal float64) goals {
		return goals{{Signal: "skill", Ideal: ideal, Limit: matchmaking.NoLimit}}
	}
	tests := []struct {
		name         string
		distribution simulation.Distribution
		ideal        float64
		want         float64
	}{
		{"normal", simulation.Normal{Average: 1500, Deviation: 100}, 100, 0.52},
		{"normal without deviation", simulation.Normal{Average: 1500}, 1e-9, 1},
		{"uniform", simulation.Uniform{Min: 4, Max: 6}, 1, 0.75},
		{"weights", simulation.Weights[float64]{0: 3, 1: 1}, 0.5, 0.625},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			report := simulate(t, duel(t, within(1e9)...), within(tt.ideal), solos(20, signals{"skill": tt.distribution}))

			if got := float64(report.IdealByGoal[0]) / float64(report.Matches); !isAbout(got, tt.want) {
				t.Fatalf("matches at the ideal = %.3f, want about %.3f", got, tt.want)
			}
		})
	}
}

func TestDayCountsAMatchAsIdealOnlyWhenEveryGoalIs(t *testing.T) {
	measured := goals{
		{Signal: "skill", Ideal: 1, Limit: matchmaking.NoLimit},
		{Signal: "playstyle", Ideal: 1, Limit: matchmaking.NoLimit},
	}
	coin := simulation.Weights[float64]{0: 1, 5: 1}
	loose := slices.Clone(measured)
	loose[0].Ideal, loose[1].Ideal = 1e9, 1e9

	report := simulate(t, duel(t, loose...), measured, solos(5, signals{"skill": coin, "playstyle": coin}))

	for i, ideal := range append(slices.Clone(report.IdealByGoal), report.IdealMatches) {
		want := []float64{0.5, 0.5, 0.25}[i]
		if got := float64(ideal) / float64(report.Matches); !isAbout(got, want) {
			t.Fatalf("ideal matches %d = %.3f, want about %.2f", i, got, want)
		}
	}
}

func duelInRegions(t *testing.T, ideal, limit int) matchmaking.Queue {
	t.Helper()
	two, solo := matchmaking.Range{Min: 2, Max: 2}, matchmaking.Range{Min: 1, Max: 1}
	queue, err := matchmaking.NewQueue(matchmaking.Rules{
		Name: "duel", Teams: two, TeamSize: solo, Patience: time.Minute, TicketLifetime: 5 * time.Minute,
		Regions: matchmaking.Regions{Names: []matchmaking.Region{"sa", "us"}, Ideal: ideal, Limit: limit},
	})
	if err != nil {
		t.Fatalf("NewQueue: %v", err)
	}
	return queue
}

func TestDayMeasuresTheLatency(t *testing.T) {
	players := solos(20, nil)
	players.Locations = map[string]simulation.Location{
		"brazil": {Weight: 3, Latencies: map[matchmaking.Region]int{"sa": 20, "us": 130}},
		"texas":  {Weight: 1, Latencies: map[matchmaking.Region]int{"sa": 140, "us": 50}},
	}

	near := simulate(t, duelInRegions(t, 80, 80), nil, players)
	far := simulate(t, duelInRegions(t, 200, 200), nil, players)

	brazil, texas := near.Latency("sa"), near.Latency("us")
	if want := (simulation.Latency{Matches: brazil.Matches, Median: 20, P95: 20}); brazil != want || !isAbout(float64(brazil.Matches), 10_800) {
		t.Fatalf("sa = %+v, want about 10800 matches of brazilians", brazil)
	}
	if want := (simulation.Latency{Matches: texas.Matches, Median: 50, P95: 50}); texas != want || texas.Matches == 0 {
		t.Fatalf("us = %+v, want only texans", texas)
	}
	if got := far.Latency("sa", "us"); got.Matches != far.Matches || got.Median != 20 || got.P95 < 130 || got.P95Gap < 80 {
		t.Fatalf("latency = %+v of %d matches, want players far from their region", got, far.Matches)
	}
	if got := near.Latency("eu"); got != (simulation.Latency{}) {
		t.Fatalf("eu = %+v, want no matches", got)
	}
}

func TestDayCountsTheLatencyOfEveryPlayerInAGroup(t *testing.T) {
	one, three := matchmaking.Range{Min: 1, Max: 1}, matchmaking.Range{Min: 3, Max: 3}
	queue, err := matchmaking.NewQueue(matchmaking.Rules{
		Name: "raid", Teams: one, TeamSize: three, Patience: time.Minute, TicketLifetime: 5 * time.Minute,
		Regions: matchmaking.Regions{Names: []matchmaking.Region{"sa", "us"}, Ideal: 200, Limit: 200},
	})
	if err != nil {
		t.Fatalf("NewQueue: %v", err)
	}
	players := solos(20, nil)
	players.GroupSizes = simulation.Weights[int]{1: 2, 3: 8}
	players.Locations = map[string]simulation.Location{
		"brazil": {Weight: 1, Latencies: map[matchmaking.Region]int{"sa": 20, "us": 130}},
		"texas":  {Weight: 1, Latencies: map[matchmaking.Region]int{"sa": 140, "us": 50}},
	}

	report := simulate(t, queue, nil, players)

	if got := report.Latency("us").P95; got != 50 {
		t.Fatalf("95%% latency = %d, want 50: full groups play at home and few players travel", got)
	}
}

func TestDayStopsWhenNobodyCanPlay(t *testing.T) {
	impossible := matchmaking.Goal{Signal: "skill", Ideal: 1e-9, Limit: 1e-9}
	players := solos(100, signals{"skill": simulation.Uniform{Min: 0, Max: 1}})

	report := simulate(t, duel(t, impossible), goals{impossible}, players)

	wait := report.Wait(1)
	if report.Matches != 0 || wait.NeverMatched != wait.Players || wait.Players < 1_000 || wait.Players > 1_100 {
		t.Fatalf("matches = %d and %d of %d never matched, want none and about 1000", report.Matches, wait.NeverMatched, wait.Players)
	}
}

func TestDayIsTheSameForTheSameSeed(t *testing.T) {
	skill := goals{{Signal: "skill", Ideal: 50, Limit: 200}}
	players := solos(10, signals{"skill": simulation.Normal{Average: 1500, Deviation: 300}})

	first := simulate(t, duel(t, skill...), skill, players)
	second := simulate(t, duel(t, skill...), skill, players)
	other, err := simulation.Day(t.Context(), duel(t, skill...), skill, players, 2)
	if err != nil {
		t.Fatalf("Day: %v", err)
	}

	if !reflect.DeepEqual(first, second) {
		t.Fatal("two days with the same seed are different")
	}
	if reflect.DeepEqual(first, other) {
		t.Fatal("two days with different seeds are the same")
	}
}

func TestDayStopsWithItsContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if _, err := simulation.Day(ctx, duel(t), nil, solos(1, nil), 1); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want %v", err, context.Canceled)
	}
}

func TestDayRejectsInvalidPlayers(t *testing.T) {
	skill := func(distribution simulation.Distribution) func(*simulation.Players) {
		return func(players *simulation.Players) { players.Signals = signals{"skill": distribution} }
	}
	arrivals := func(quietest, busiest float64) func(*simulation.Players) {
		return func(players *simulation.Players) {
			players.Arrivals = simulation.Arrivals{Quietest: quietest, Busiest: busiest}
		}
	}
	tests := []struct {
		name   string
		modify func(*simulation.Players)
		want   error
	}{
		{"no arrivals", arrivals(0, 10), simulation.ErrInvalidArrivals},
		{"quietest above the busiest", arrivals(11, 10), simulation.ErrInvalidArrivals},
		{"too many arrivals", arrivals(1, 10_001), simulation.ErrInvalidArrivals},
		{"arrivals that are not a number", arrivals(math.NaN(), 10), simulation.ErrInvalidArrivals},
		{"no group sizes", func(players *simulation.Players) { players.GroupSizes = nil }, simulation.ErrInvalidWeights},
		{"negative weight", func(players *simulation.Players) { players.GroupSizes = simulation.Weights[int]{1: 2, 2: -1} }, simulation.ErrInvalidWeights},
		{"group larger than a team", func(players *simulation.Players) { players.GroupSizes = simulation.Weights[int]{2: 1} }, matchmaking.ErrInvalidGroup},
		{"weights that total zero", skill(simulation.Weights[float64]{1: 0}), simulation.ErrInvalidWeights},
		{"negative deviation", skill(simulation.Normal{Deviation: -1}), simulation.ErrInvalidDeviation},
		{"minimum above the maximum", skill(simulation.Uniform{Min: 2, Max: 1}), simulation.ErrInvalidRange},
		{"negative weight of a location", func(players *simulation.Players) {
			players.Locations = map[string]simulation.Location{"brazil": {Weight: 1}, "texas": {Weight: -1}}
		}, simulation.ErrInvalidWeights},
		{"no value for a goal", func(*simulation.Players) {}, matchmaking.ErrMissingSignal},
	}
	queue := duel(t, matchmaking.Goal{Signal: "skill", Ideal: 1, Limit: 1})
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			players := solos(10, nil)
			tt.modify(&players)

			if _, err := simulation.Day(t.Context(), queue, nil, players, 1); !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}
}
