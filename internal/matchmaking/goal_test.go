package matchmaking_test

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/lisboon/lexy/internal/matchmaking"
)

type signals = map[matchmaking.Signal]float64

type group struct {
	size    int
	signals signals
}

func spread(signal matchmaking.Signal, ideal, limit float64) matchmaking.Goal {
	return matchmaking.Goal{Signal: signal, Measure: matchmaking.MeasureSpread, Ideal: ideal, Limit: limit}
}

func balance(signal matchmaking.Signal, ideal, limit float64) matchmaking.Goal {
	return matchmaking.Goal{Signal: signal, Measure: matchmaking.MeasureBalance, Ideal: ideal, Limit: limit}
}

func withBonus(goal matchmaking.Goal, bonus map[int]float64) matchmaking.Goal {
	goal.GroupBonus = bonus
	return goal
}

func skilled(size int, skill float64) group {
	return group{size, signals{"skill": skill}}
}

func solos(skills ...float64) []group {
	groups := make([]group, len(skills))
	for i, skill := range skills {
		groups[i] = skilled(1, skill)
	}
	return groups
}

func queueWithGoals(t *testing.T, teams, teamSize matchmaking.Range, goals ...matchmaking.Goal) matchmaking.Queue {
	t.Helper()
	queue, err := matchmaking.NewQueue(matchmaking.Rules{
		Name: "ranked", Teams: teams, TeamSize: teamSize, Patience: 10 * time.Second, TicketLifetime: time.Minute, Goals: goals,
	})
	if err != nil {
		t.Fatalf("NewQueue: %v", err)
	}
	return queue
}

func ticketsFor(t *testing.T, queue matchmaking.Queue, groups []group) []*matchmaking.Ticket {
	t.Helper()
	tickets := make([]*matchmaking.Ticket, len(groups))
	for i, group := range groups {
		tickets[i] = ticketWithSignals(t, queue, fmt.Sprint(i), group.size, group.signals, start.Add(time.Duration(i)*time.Millisecond))
	}
	return tickets
}

func TestNewQueueRejectsInvalidGoals(t *testing.T) {
	tests := []struct {
		name  string
		goals []matchmaking.Goal
	}{
		{"no signal", []matchmaking.Goal{spread("", 1, 2)}},
		{"unknown measure", []matchmaking.Goal{{Signal: "skill", Measure: 2, Ideal: 1, Limit: 2}}},
		{"ideal of zero", []matchmaking.Goal{spread("skill", 0, 2)}},
		{"ideal that is not a number", []matchmaking.Goal{spread("skill", math.NaN(), 2)}},
		{"ideal without a bound", []matchmaking.Goal{spread("skill", matchmaking.NoLimit, matchmaking.NoLimit)}},
		{"limit below the ideal", []matchmaking.Goal{spread("skill", 2, 1)}},
		{"limit that is not a number", []matchmaking.Goal{spread("skill", 1, math.NaN())}},
		{"infinite limit", []matchmaking.Goal{spread("skill", 1, math.Inf(1))}},
		{"bonus on a spread", []matchmaking.Goal{withBonus(spread("skill", 1, 2), map[int]float64{2: 25})}},
		{"bonus for an empty group", []matchmaking.Goal{withBonus(balance("skill", 1, 2), map[int]float64{0: 25})}},
		{"bonus for a group larger than a team", []matchmaking.Goal{withBonus(balance("skill", 1, 2), map[int]float64{6: 25})}},
		{"bonus that is not a number", []matchmaking.Goal{withBonus(balance("skill", 1, 2), map[int]float64{2: math.NaN()})}},
		{"repeated goal", []matchmaking.Goal{spread("skill", 1, 2), spread("skill", 3, 4)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := matchmaking.NewQueue(matchmaking.Rules{
				Name: "ranked", Teams: exactly(2), TeamSize: exactly(5), TicketLifetime: time.Minute, Goals: tt.goals,
			})

			if !errors.Is(err, matchmaking.ErrInvalidGoal) {
				t.Fatalf("err = %v, want %v", err, matchmaking.ErrInvalidGoal)
			}
		})
	}
}

func TestNewTicketRejectsInvalidSignals(t *testing.T) {
	queue := queueWithGoals(t, exactly(2), exactly(1), spread("playstyle", 1, 2), balance("skill", 1, 2))
	tests := []struct {
		name    string
		signals signals
		want    error
	}{
		{"none", nil, matchmaking.ErrMissingSignal},
		{"one of two", signals{"playstyle": 0.5}, matchmaking.ErrMissingSignal},
		{"not a number", signals{"playstyle": 0.5, "skill": math.NaN()}, matchmaking.ErrInvalidSignal},
		{"too large", signals{"playstyle": 0.5, "skill": -1e9 - 1}, matchmaking.ErrInvalidSignal},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := queue.NewTicket(matchmaking.TicketRequest{ID: "1", Players: []matchmaking.PlayerID{"ana"}, Signals: tt.signals}, start)

			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestFormMatchesWithGoals(t *testing.T) {
	soon, late := start.Add(time.Second), start.Add(11*time.Second)
	skill := spread("skill", 100, 200)
	fair := balance("skill", 10, 50)
	style := spread("playstyle", 0.4, 0.4)
	friends := map[int]float64{2: 100}
	tests := []struct {
		name     string
		teams    matchmaking.Range
		teamSize matchmaking.Range
		goals    []matchmaking.Goal
		groups   []group
		now      time.Time
		want     string
	}{
		{"nearest skill first", exactly(2), exactly(1), []matchmaking.Goal{skill}, solos(1500, 1540, 1490, 1545), soon, "0 v 2 | 1 v 3"},
		{"the oldest of equal skill first", exactly(2), exactly(1), []matchmaking.Goal{skill}, solos(1500, 1500, 1500), soon, "0 v 1"},
		{"at the ideal", exactly(2), exactly(1), []matchmaking.Goal{skill}, solos(1500, 1600), soon, "0 v 1"},
		{"beyond the ideal before the patience ends", exactly(2), exactly(1), []matchmaking.Goal{skill}, solos(1500, 1601), soon, ""},
		{"at the limit when the patience ends", exactly(2), exactly(1), []matchmaking.Goal{skill}, solos(1500, 1700), late, "0 v 1"},
		{"never beyond the limit", exactly(2), exactly(1), []matchmaking.Goal{skill}, solos(1500, 1701), late, ""},
		{"any two groups of a larger match", exactly(2), exactly(2), []matchmaking.Goal{skill}, solos(1500, 1550, 1450, 1500), soon, "0+3 v 1+2"},
		{"half of the spread away in a larger match", exactly(2), exactly(2), []matchmaking.Goal{skill}, solos(1500, 1551, 1449, 1500), soon, ""},
		{"no limit", exactly(2), exactly(1), []matchmaking.Goal{spread("skill", 100, matchmaking.NoLimit)}, solos(0, 9000), late, "0 v 1"},
		{"every goal at once", exactly(2), exactly(1), []matchmaking.Goal{skill, style}, []group{
			{1, signals{"skill": 1500, "playstyle": 0.1}},
			{1, signals{"skill": 1500, "playstyle": 0.9}},
			{1, signals{"skill": 1540, "playstyle": 0.2}},
		}, soon, "0 v 2"},
		{"players change sides to balance the teams", exactly(2), exactly(2), []matchmaking.Goal{fair}, solos(1500, 1510, 1520, 1530), soon, "2+1 v 0+3"},
		{"another player balances the teams", exactly(2), exactly(1), []matchmaking.Goal{style, fair}, []group{
			{1, signals{"skill": 1500, "playstyle": 0.5}},
			{1, signals{"skill": 1600, "playstyle": 0.5}},
			{1, signals{"skill": 1505, "playstyle": 0.6}},
		}, soon, "0 v 2"},
		{"the first player is never replaced", exactly(2), exactly(1), []matchmaking.Goal{style, fair}, []group{
			{1, signals{"skill": 1500, "playstyle": 0.5}},
			{1, signals{"skill": 1540, "playstyle": 0.5}},
			{1, signals{"skill": 1541, "playstyle": 0.6}},
		}, late, "0 v 1"},
		{"one healer in each team", exactly(2), exactly(2), []matchmaking.Goal{fair, balance("healers", 0.1, 0.1)}, []group{
			{1, signals{"skill": 1500, "healers": 1}},
			{1, signals{"skill": 1500, "healers": 1}},
			{1, signals{"skill": 1500, "healers": 0}},
			{1, signals{"skill": 1500, "healers": 0}},
		}, soon, "2+1 v 0+3"},
		{"goals with very different scales", exactly(2), exactly(2), []matchmaking.Goal{balance("healers", 0.1, 0.1), balance("skill", 100, 100)}, []group{
			{1, signals{"skill": 1600, "healers": 1}},
			{1, signals{"skill": 1500, "healers": 1}},
			{1, signals{"skill": 1510, "healers": 0}},
			{1, signals{"skill": 1510, "healers": 0}},
		}, soon, "2+1 v 0+3"},
		{"unbalanced teams keep waiting", exactly(2), exactly(1), []matchmaking.Goal{fair}, solos(1500, 1511), soon, ""},
		{"exactly at the ideal in spite of rounding", exactly(2), exactly(1), []matchmaking.Goal{balance("healers", 0.2, 0.2)}, []group{{1, signals{"healers": 0.8}}, {1, signals{"healers": 0.6}}}, soon, "0 v 1"},
		{"exactly at the limit in spite of rounding", exactly(2), exactly(1), []matchmaking.Goal{balance("healers", 0.1, 0.2)}, []group{{1, signals{"healers": 0.8}}, {1, signals{"healers": 0.6}}}, late, "0 v 1"},
		{"less balanced teams when the patience ends", exactly(2), exactly(1), []matchmaking.Goal{fair}, solos(1500, 1550), late, "0 v 1"},
		{"never less balanced than the limit", exactly(2), exactly(1), []matchmaking.Goal{fair}, solos(1500, 1551), late, ""},
		{"a player out of the limit does not stop the others", matchmaking.Range{Min: 2, Max: 3}, exactly(1), []matchmaking.Goal{fair}, solos(1500, 1500, 9000), late, "0 v 1"},
		{"the largest match within the limit", matchmaking.Range{Min: 2, Max: 5}, exactly(1), []matchmaking.Goal{fair}, solos(1500, 1500, 1500, 1500, 9000), late, "0 v 1 v 2 v 3"},
		{"players far apart form separate matches", matchmaking.Range{Min: 2, Max: 5}, exactly(1), []matchmaking.Goal{fair}, solos(1500, 1500, 9000, 9000, 9000), late, "0 v 1 | 2 v 3 v 4"},
		{"smaller teams without a player out of the limit", exactly(2), matchmaking.Range{Min: 1, Max: 2}, []matchmaking.Goal{fair}, solos(1500, 1500, 9000), late, "0 v 1"},
		{"every team counts, not only the two that change places", matchmaking.Range{Min: 2, Max: 4}, exactly(1), []matchmaking.Goal{fair}, solos(1530, 1610, 1510, 1500, 1530, 1550), late, "0 v 4 v 2 v 3"},
		{"players of a team left out can still balance the others", matchmaking.Range{Min: 2, Max: 4}, exactly(1), []matchmaking.Goal{fair}, solos(1560, 1510, 1600, 1520), late, "0 v 1 v 3"},
		{"the team left out is the worst for its goal", matchmaking.Range{Min: 2, Max: 3}, matchmaking.Range{Min: 1, Max: 2}, []matchmaking.Goal{fair, balance("healers", 0.1, 0.5)}, []group{
			{2, signals{"skill": 1550, "healers": 1}},
			{1, signals{"skill": 1570, "healers": 0}},
			{1, signals{"skill": 1540, "healers": 0}},
		}, late, "1 v 2"},
		{"each player counts the same in a team", exactly(2), exactly(3), []matchmaking.Goal{fair}, []group{skilled(2, 1400), skilled(1, 1700), skilled(3, 1500)}, soon, "0+1 v 2"},
		{"another team of friends when the older groups do not balance", exactly(2), exactly(3), []matchmaking.Goal{fair}, []group{skilled(3, 1510), skilled(2, 1580), skilled(1, 1540), skilled(3, 1540)}, late, "0 v 3"},
		{"friends without a bonus", exactly(2), exactly(2), []matchmaking.Goal{fair}, []group{skilled(2, 1500), skilled(1, 1600), skilled(1, 1600)}, late, ""},
		{"friends with a bonus face stronger players", exactly(2), exactly(2), []matchmaking.Goal{withBonus(fair, friends)}, []group{skilled(2, 1500), skilled(1, 1600), skilled(1, 1600)}, soon, "0 v 1+2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			queue := queueWithGoals(t, tt.teams, tt.teamSize, tt.goals...)

			got := describe(queue.FormMatches(ticketsFor(t, queue, tt.groups), tt.now))

			if got != tt.want {
				t.Fatalf("matches = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestEveryMatchMeetsEveryGoal(t *testing.T) {
	goals := []matchmaking.Goal{
		spread("skill", 300, 600),
		spread("playstyle", 0.4, 0.8),
		withBonus(balance("skill", 20, 60), map[int]float64{2: 25, 3: 50, 5: 90}),
	}
	queue := queueWithGoals(t, exactly(2), exactly(5), goals...)
	sizes := []int{1, 1, 2, 1, 3, 1, 1, 2, 5}
	groups := make([]group, 600)
	for i := range groups {
		groups[i] = group{sizes[i%len(sizes)], signals{
			"skill":     float64(1000 + i*379%1000),
			"playstyle": float64(i*61%100) / 100,
		}}
	}
	for _, tt := range []struct {
		name     string
		now      time.Time
		accepted func(matchmaking.Goal) float64
	}{
		{"ideal", start.Add(5 * time.Second), func(goal matchmaking.Goal) float64 { return goal.Ideal }},
		{"limit", start.Add(15 * time.Second), func(goal matchmaking.Goal) float64 { return goal.Limit }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tickets := ticketsFor(t, queue, groups)

			matches := queue.FormMatches(tickets, tt.now)

			if len(matches) < 80 {
				t.Fatalf("matches = %d, want at least 80 of 113", len(matches))
			}
			matched := make(map[*matchmaking.Ticket]bool)
			for _, match := range matches {
				for _, goal := range goals {
					if got := measure(goal, match, tickets, groups); got > tt.accepted(goal)+1e-9 {
						t.Fatalf("%s = %v, want at most %v", goal.Signal, got, tt.accepted(goal))
					}
				}
				for _, team := range match.Teams {
					players := 0
					for _, ticket := range team {
						if matched[ticket] {
							t.Fatalf("ticket %s has two matches", ticket.ID())
						}
						matched[ticket] = true
						players += len(ticket.Players())
					}
					if players != 5 {
						t.Fatalf("team has %d players, want 5", players)
					}
				}
			}
		})
	}
}

func measure(goal matchmaking.Goal, match matchmaking.Match, tickets []*matchmaking.Ticket, groups []group) float64 {
	var values []float64
	for _, team := range match.Teams {
		var total, players float64
		for _, ticket := range team {
			group := groups[slices.Index(tickets, ticket)]
			value := group.signals[goal.Signal]
			if goal.Measure == matchmaking.MeasureSpread {
				values = append(values, value)
			}
			total += float64(group.size) * (value + goal.GroupBonus[group.size])
			players += float64(group.size)
		}
		if goal.Measure == matchmaking.MeasureBalance {
			values = append(values, total/players)
		}
	}
	return slices.Max(values) - slices.Min(values)
}

func TestFormMatchesSkipsTicketsWithoutASignal(t *testing.T) {
	before := queueWithGoals(t, exactly(2), exactly(1))
	after := queueWithGoals(t, exactly(2), exactly(1), spread("skill", 100, 100))
	tickets := []*matchmaking.Ticket{
		mustTicket(t, before, "old", 1, start),
		ticketWithSignals(t, after, "new", 1, signals{"skill": 0}, start),
	}

	if got := describe(after.FormMatches(tickets, start)); got != "" {
		t.Fatalf("matches = %q, want none", got)
	}
}

func TestSignalsWithoutAGoalChangeNothing(t *testing.T) {
	queue := queueWithGoals(t, exactly(2), exactly(1))
	groups := []group{{1, signals{"": 0}}, {1, signals{"": 500}}, {1, signals{"": 0}}}

	if got := describe(queue.FormMatches(ticketsFor(t, queue, groups), start.Add(time.Second))); got != "0 v 1" {
		t.Fatalf("matches = %q, want \"0 v 1\"", got)
	}
}

func TestQueueAndTicketKeepTheirOwnValues(t *testing.T) {
	bonus := map[int]float64{2: 100}
	queue := queueWithGoals(t, exactly(2), exactly(2), withBonus(balance("skill", 10, 10), bonus))
	skill := signals{"skill": 1500}
	pair := ticketWithSignals(t, queue, "pair", 2, skill, start)
	tickets := []*matchmaking.Ticket{
		pair,
		ticketWithSignals(t, queue, "ana", 1, signals{"skill": 1600}, start),
		ticketWithSignals(t, queue, "bia", 1, signals{"skill": 1600}, start),
	}

	bonus[2], skill["skill"] = 0, 0

	if got := describe(queue.FormMatches(tickets, start)); got != "pair v ana+bia" {
		t.Fatalf("matches = %q, want \"pair v ana+bia\"", got)
	}
}

func TestGoalIsIdeal(t *testing.T) {
	bonus := map[int]float64{2: 100}
	tests := []struct {
		name string
		goal matchmaking.Goal
		want bool
	}{
		{"spread at the ideal", spread("skill", 300, 300), true},
		{"spread beyond the ideal", spread("skill", 299, 300), false},
		{"balance at the ideal", balance("skill", 50, 300), true},
		{"balance beyond the ideal", balance("skill", 49, 300), false},
		{"balance with a bonus", withBonus(balance("skill", 50, 300), bonus), true},
		{"balance beyond the ideal with a bonus", withBonus(balance("skill", 49, 300), bonus), false},
	}
	anything := matchmaking.Range{Min: 1, Max: 2}
	queue := queueWithGoals(t, exactly(2), anything, spread("skill", 1000, 1000))
	matches := queue.FormMatches(ticketsFor(t, queue, []group{skilled(2, 1500), skilled(1, 1400), skilled(1, 1700)}), start)
	if got := describe(matches); got != "0 v 1+2" {
		t.Fatalf("matches = %q, want \"0 v 1+2\"", got)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.goal.IsIdeal(matches[0]); got != tt.want {
				t.Fatalf("IsIdeal = %t, want %t", got, tt.want)
			}
		})
	}
}
