package matchmaking_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lisboon/lexy/internal/matchmaking"
)

func waitingGroups(t *testing.T, queue matchmaking.Queue, sizes ...int) []*matchmaking.Ticket {
	t.Helper()
	tickets := make([]*matchmaking.Ticket, len(sizes))
	for i, size := range sizes {
		tickets[i] = mustTicket(t, queue, fmt.Sprint(i), size, start.Add(time.Duration(i)*time.Millisecond))
	}
	return tickets
}

func describe(matches []matchmaking.Match) string {
	described := make([]string, len(matches))
	for i, match := range matches {
		teams := make([]string, len(match.Teams))
		for j, team := range match.Teams {
			ids := make([]string, len(team))
			for k, ticket := range team {
				ids[k] = string(ticket.ID())
			}
			teams[j] = strings.Join(ids, "+")
		}
		described[i] = strings.Join(teams, " v ")
	}
	return strings.Join(described, " | ")
}

func TestFormMatches(t *testing.T) {
	soon, late := start.Add(time.Second), start.Add(11*time.Second)
	between := func(minimum, maximum int) matchmaking.Range {
		return matchmaking.Range{Min: minimum, Max: maximum}
	}
	tests := []struct {
		name     string
		teams    matchmaking.Range
		teamSize matchmaking.Range
		groups   []int
		now      time.Time
		want     string
	}{
		{"nobody waiting", exactly(2), exactly(1), nil, soon, ""},
		{"solo by order of arrival", exactly(2), exactly(1), []int{1, 1, 1, 1, 1}, soon, "0 v 1 | 2 v 3"},
		{"duos keep together", exactly(2), exactly(2), []int{1, 2, 1, 2}, soon, "0+2 v 1"},
		{"groups that total enough players but not two teams", exactly(2), exactly(5), []int{4, 4, 2}, late, ""},
		{"a younger group completes the team that the older one cannot", exactly(2), exactly(5), []int{4, 2, 5, 1}, soon, "0+3 v 2"},
		{"the oldest choice that still completes the team", exactly(1), exactly(5), []int{3, 1, 2}, soon, "0+2"},
		{"an older duo before two younger solos", exactly(1), exactly(3), []int{1, 2, 1, 1}, soon, "0+1"},
		{"a group without partners does not block the others", exactly(2), exactly(4), []int{3, 2, 2, 4}, soon, "1+2 v 3"},
		{"older solos before a younger duo", exactly(2), exactly(2), []int{1, 1, 1, 1, 2}, soon, "0+1 v 2+3"},
		{"larger groups first when the solos would leave them without a team", exactly(3), exactly(3), []int{1, 1, 1, 2, 1, 2, 2}, soon, "0+3 v 5+1 v 6+2"},
		{"not enough teams before the patience ends", between(2, 4), exactly(1), []int{1, 1, 1}, start.Add(10*time.Second - 1), ""},
		{"fewer teams when the patience ends", between(2, 4), exactly(1), []int{1, 1, 1}, start.Add(10 * time.Second), "0 v 1 v 2"},
		{"never fewer than the minimum of teams", between(2, 4), exactly(1), []int{1}, late, ""},
		{"smaller team after the patience ends", exactly(1), between(2, 4), []int{1, 2}, late, "0+1"},
		{"never a team below the minimum", exactly(1), between(2, 4), []int{1}, late, ""},
		{"two players split into two teams", exactly(2), between(1, 2), []int{1, 1}, late, "0 v 1"},
		{"smaller teams when there are not enough for full ones", between(3, 4), between(1, 4), []int{1, 1, 1, 1, 1, 1}, late, "0+1 v 2+3 v 4+5"},
		{"a large group faces smaller teams", exactly(3), between(1, 4), []int{3, 1, 1}, late, "0 v 1 v 2"},
		{"smaller teams wait for the patience to end", exactly(2), between(1, 2), []int{1, 1}, soon, ""},
		{"a full match is preferred even after the patience ends", exactly(1), between(1, 4), []int{1, 2, 3}, late, "0+2 | 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			queue := mustQueue(t, tt.teams, tt.teamSize)

			got := describe(queue.FormMatches(waitingGroups(t, queue, tt.groups...), tt.now))

			if got != tt.want {
				t.Fatalf("matches = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestOnlyTheTicketThatWaitedStartsAPartialMatch(t *testing.T) {
	queue := mustQueue(t, matchmaking.Range{Min: 1, Max: 2}, matchmaking.Range{Min: 2, Max: 4})
	alone := mustTicket(t, queue, "alone", 1, start)
	recent := mustTicket(t, queue, "recent", 4, start.Add(5*time.Second))

	got := describe(queue.FormMatches([]*matchmaking.Ticket{alone, recent}, start.Add(11*time.Second)))

	if got != "" {
		t.Fatalf("matches = %q, want none", got)
	}
}

func TestFormMatchesSkipsTicketsThatCannotPlay(t *testing.T) {
	queue := mustQueue(t, exactly(1), exactly(2))
	other, err := matchmaking.NewQueue(matchmaking.Rules{Name: "casual", Teams: exactly(1), TeamSize: exactly(2), TicketLifetime: time.Minute})
	if err != nil {
		t.Fatalf("NewQueue: %v", err)
	}
	larger := mustQueue(t, exactly(1), exactly(3))
	cancelled := mustTicket(t, queue, "cancelled", 2, start)
	if err := cancelled.Cancel(start); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	now := start.Add(time.Minute)
	tickets := []*matchmaking.Ticket{
		cancelled,
		mustTicket(t, queue, "expired", 2, start),
		mustTicket(t, other, "other-queue", 2, now),
		mustTicket(t, larger, "too-large", 3, now),
		mustTicket(t, queue, "ready", 2, now),
	}

	first := describe(queue.FormMatches(tickets, now))
	second := describe(queue.FormMatches(tickets, now))

	if first != "ready" || second != "" {
		t.Fatalf("matches = %q then %q, want \"ready\" then none", first, second)
	}
}

func TestMatchedTicketCannotBeCancelledAndDoesNotExpire(t *testing.T) {
	queue := mustQueue(t, exactly(2), exactly(1))
	ticket := mustTicket(t, queue, "1", 1, start)
	queue.FormMatches([]*matchmaking.Ticket{ticket, mustTicket(t, queue, "2", 1, start)}, start)

	if err := ticket.Cancel(start); !errors.Is(err, matchmaking.ErrTicketMatched) {
		t.Fatalf("Cancel = %v, want %v", err, matchmaking.ErrTicketMatched)
	}
	if got := ticket.Status(start.Add(time.Hour)); got != matchmaking.StatusMatched {
		t.Fatalf("status = %v, want matched", got)
	}
}

func TestFormMatchesSortsByArrival(t *testing.T) {
	queue := mustQueue(t, exactly(2), exactly(1))
	tickets := waitingGroups(t, queue, 1, 1, 1)
	slices.Reverse(tickets)

	if got := describe(queue.FormMatches(tickets, start.Add(time.Second))); got != "0 v 1" {
		t.Fatalf("matches = %q, want \"0 v 1\"", got)
	}
}

func TestFormMatchesNeverLeavesAFullTeamBehind(t *testing.T) {
	for size := 1; size <= 5; size++ {
		queue := mustQueue(t, exactly(1), exactly(size))
		for _, groups := range groupsUpTo(size, 6) {
			tickets := waitingGroups(t, queue, groups...)

			matches := queue.FormMatches(tickets, start.Add(time.Second))

			left := slices.Clone(groups)
			for _, match := range matches {
				players := 0
				for _, ticket := range match.Teams[0] {
					position := slices.Index(tickets, ticket)
					if left[position] == 0 {
						t.Fatalf("groups %v: ticket %s has two matches", groups, ticket.ID())
					}
					left[position] = 0
					players += len(ticket.Players())
				}
				if players != size {
					t.Fatalf("groups %v: team has %d players, want %d", groups, players, size)
				}
			}
			left = slices.DeleteFunc(left, func(players int) bool { return players == 0 })
			if canTotal(left, size) {
				t.Fatalf("groups %v: %v left behind could still form a team of %d", groups, left, size)
			}
		}
	}
}

func TestAMatchIsFormedWheneverOneIsPossible(t *testing.T) {
	ranges := []matchmaking.Range{{Min: 1, Max: 2}, {Min: 1, Max: 3}, {Min: 2, Max: 3}, {Min: 2, Max: 2}}
	for _, teams := range ranges {
		for _, teamSize := range ranges {
			queue := mustQueue(t, teams, teamSize)
			for _, groups := range groupsUpTo(teamSize.Max, 6) {
				possible := false
				for count := teams.Min; count <= teams.Max; count++ {
					possible = possible || canFill(make([]int, count), groups, teamSize)
				}

				matches := queue.FormMatches(waitingGroups(t, queue, groups...), start.Add(11*time.Second))

				if formed := len(matches) > 0; formed != possible {
					t.Fatalf("teams %v, team size %v, groups %v: formed = %t, want %t", teams, teamSize, groups, formed, possible)
				}
			}
		}
	}
}

func canFill(teams, groups []int, teamSize matchmaking.Range) bool {
	if len(groups) == 0 {
		return slices.Min(teams) >= teamSize.Min
	}
	for i := range teams {
		if teams[i]+groups[0] > teamSize.Max {
			continue
		}
		teams[i] += groups[0]
		filled := canFill(teams, groups[1:], teamSize)
		teams[i] -= groups[0]
		if filled {
			return true
		}
	}
	return canFill(teams, groups[1:], teamSize)
}

func groupsUpTo(maxSize, count int) [][]int {
	if count == 0 {
		return [][]int{nil}
	}
	shorter := groupsUpTo(maxSize, count-1)
	all := shorter
	for _, groups := range shorter {
		if len(groups) < count-1 {
			continue
		}
		for size := 1; size <= maxSize; size++ {
			all = append(all, append(slices.Clone(groups), size))
		}
	}
	return all
}

func canTotal(sizes []int, players int) bool {
	if players == 0 {
		return true
	}
	if players < 0 || len(sizes) == 0 {
		return false
	}
	return canTotal(sizes[1:], players-sizes[0]) || canTotal(sizes[1:], players)
}
