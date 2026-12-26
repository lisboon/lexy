package matchmaking_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lisboon/lexy/internal/matchmaking"
)

var start = time.Date(2026, time.December, 24, 12, 0, 0, 0, time.UTC)

func exactly(n int) matchmaking.Range {
	return matchmaking.Range{Min: n, Max: n}
}

func mustQueue(t *testing.T, teams, teamSize matchmaking.Range) matchmaking.Queue {
	t.Helper()
	queue, err := matchmaking.NewQueue(matchmaking.Rules{
		Name: "ranked", Teams: teams, TeamSize: teamSize, Patience: 10 * time.Second, TicketLifetime: time.Minute,
	})
	if err != nil {
		t.Fatalf("NewQueue: %v", err)
	}
	return queue
}

func mustTicket(t *testing.T, queue matchmaking.Queue, id string, players int, createdAt time.Time) *matchmaking.Ticket {
	t.Helper()
	return ticketWithSignals(t, queue, id, players, nil, createdAt)
}

func ticketWithSignals(t *testing.T, queue matchmaking.Queue, id string, players int, signals map[matchmaking.Signal]float64, createdAt time.Time) *matchmaking.Ticket {
	t.Helper()
	ids := make([]matchmaking.PlayerID, players)
	for i := range ids {
		ids[i] = matchmaking.PlayerID(id + "-" + strings.Repeat("x", i+1))
	}
	ticket, err := queue.NewTicket(matchmaking.TicketRequest{ID: matchmaking.TicketID(id), Players: ids, Signals: signals}, createdAt)
	if err != nil {
		t.Fatalf("NewTicket: %v", err)
	}
	return ticket
}

func TestNewQueueRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name   string
		modify func(*matchmaking.Rules)
		want   error
	}{
		{"empty name", func(rules *matchmaking.Rules) { rules.Name = "" }, matchmaking.ErrInvalidQueueName},
		{"no teams", func(rules *matchmaking.Rules) { rules.Teams.Min = 0 }, matchmaking.ErrInvalidTeams},
		{"minimum teams above maximum", func(rules *matchmaking.Rules) { rules.Teams.Min = 3 }, matchmaking.ErrInvalidTeams},
		{"too many teams", func(rules *matchmaking.Rules) { rules.Teams.Max = 101 }, matchmaking.ErrInvalidTeams},
		{"no players in a team", func(rules *matchmaking.Rules) { rules.TeamSize.Min = 0 }, matchmaking.ErrInvalidTeamSize},
		{"too many players in a team", func(rules *matchmaking.Rules) { rules.TeamSize.Max = 51 }, matchmaking.ErrInvalidTeamSize},
		{"short lifetime", func(rules *matchmaking.Rules) { rules.TicketLifetime = time.Millisecond }, matchmaking.ErrInvalidTicketLifetime},
		{"long lifetime", func(rules *matchmaking.Rules) { rules.TicketLifetime = 2 * time.Hour }, matchmaking.ErrInvalidTicketLifetime},
		{"negative patience", func(rules *matchmaking.Rules) { rules.Patience = -1 }, matchmaking.ErrInvalidPatience},
		{"patience as long as the lifetime", func(rules *matchmaking.Rules) { rules.Patience = rules.TicketLifetime }, matchmaking.ErrInvalidPatience},
		{"fleet with a name that Kubernetes refuses", func(rules *matchmaking.Rules) { rules.Fleet, rules.MaxDuration = "Ranked", time.Hour }, matchmaking.ErrInvalidFleet},
		{"fleet with a long name", func(rules *matchmaking.Rules) { rules.Fleet, rules.MaxDuration = strings.Repeat("a", 64), time.Hour }, matchmaking.ErrInvalidFleet},
		{"fleet without a duration", func(rules *matchmaking.Rules) { rules.Fleet = "ranked" }, matchmaking.ErrInvalidFleet},
		{"fleet with a long duration", func(rules *matchmaking.Rules) { rules.Fleet, rules.MaxDuration = "ranked", 25*time.Hour }, matchmaking.ErrInvalidFleet},
		{"duration without a fleet", func(rules *matchmaking.Rules) { rules.MaxDuration = time.Hour }, matchmaking.ErrInvalidFleet},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rules := matchmaking.Rules{Name: "ranked", Teams: exactly(2), TeamSize: exactly(5), TicketLifetime: time.Minute}
			tt.modify(&rules)

			_, err := matchmaking.NewQueue(rules)

			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestNewTicketRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name    string
		id      matchmaking.TicketID
		players []matchmaking.PlayerID
		want    error
	}{
		{"empty ticket id", "", []matchmaking.PlayerID{"ana"}, matchmaking.ErrInvalidTicketID},
		{"space in player id", "1", []matchmaking.PlayerID{"a b"}, matchmaking.ErrInvalidPlayerID},
		{"long player id", "1", []matchmaking.PlayerID{matchmaking.PlayerID(strings.Repeat("a", 129))}, matchmaking.ErrInvalidPlayerID},
		{"no players", "1", nil, matchmaking.ErrInvalidGroup},
		{"group larger than a team", "1", []matchmaking.PlayerID{"ana", "bia", "caio"}, matchmaking.ErrInvalidGroup},
		{"repeated player", "1", []matchmaking.PlayerID{"ana", "ana"}, matchmaking.ErrInvalidGroup},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := mustQueue(t, exactly(2), exactly(2)).NewTicket(matchmaking.TicketRequest{ID: tt.id, Players: tt.players}, start)

			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestTicketExpiresAtTheEndOfItsLifetime(t *testing.T) {
	ticket := mustTicket(t, mustQueue(t, exactly(2), exactly(1)), "1", 1, start)

	if got := ticket.CreatedAt(); !got.Equal(start) {
		t.Fatalf("created at = %v, want %v", got, start)
	}
	if got := ticket.Status(start.Add(time.Minute - 1)); got != matchmaking.StatusWaiting {
		t.Fatalf("status before the end = %v, want waiting", got)
	}
	if got := ticket.Status(start.Add(time.Minute)); got != matchmaking.StatusExpired {
		t.Fatalf("status at the end = %v, want expired", got)
	}
	if err := ticket.Cancel(start.Add(time.Minute)); !errors.Is(err, matchmaking.ErrTicketExpired) {
		t.Fatalf("Cancel = %v, want %v", err, matchmaking.ErrTicketExpired)
	}
}

func TestCancelCanBeRepeated(t *testing.T) {
	ticket := mustTicket(t, mustQueue(t, exactly(2), exactly(1)), "1", 1, start)

	for range 2 {
		if err := ticket.Cancel(start); err != nil {
			t.Fatalf("Cancel: %v", err)
		}
	}

	if got := ticket.Status(start.Add(time.Hour)); got != matchmaking.StatusCancelled {
		t.Fatalf("status = %v, want cancelled", got)
	}
}

func TestTicketKeepsItsOwnPlayers(t *testing.T) {
	players := []matchmaking.PlayerID{"ana", "bia"}
	ticket, err := mustQueue(t, exactly(2), exactly(2)).NewTicket(matchmaking.TicketRequest{ID: "1", Players: players}, start)
	if err != nil {
		t.Fatalf("NewTicket: %v", err)
	}

	players[0] = "eve"
	ticket.Players()[1] = "eve"

	if got := ticket.Players(); !slices.Equal(got, []matchmaking.PlayerID{"ana", "bia"}) {
		t.Fatalf("players = %v, want [ana bia]", got)
	}
}
