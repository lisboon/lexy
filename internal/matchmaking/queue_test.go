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
	queue, err := matchmaking.NewQueue("ranked", teams, teamSize, 10*time.Second, time.Minute)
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
	ticket, err := queue.NewTicket(matchmaking.TicketID(id), ids, signals, createdAt)
	if err != nil {
		t.Fatalf("NewTicket: %v", err)
	}
	return ticket
}

func TestNewQueueRejectsInvalidInput(t *testing.T) {
	type input struct {
		name     matchmaking.QueueName
		teams    matchmaking.Range
		teamSize matchmaking.Range
		patience time.Duration
		lifetime time.Duration
	}
	tests := []struct {
		name   string
		modify func(*input)
		want   error
	}{
		{"empty name", func(in *input) { in.name = "" }, matchmaking.ErrInvalidQueueName},
		{"no teams", func(in *input) { in.teams.Min = 0 }, matchmaking.ErrInvalidTeams},
		{"minimum teams above maximum", func(in *input) { in.teams.Min = 3 }, matchmaking.ErrInvalidTeams},
		{"too many teams", func(in *input) { in.teams.Max = 101 }, matchmaking.ErrInvalidTeams},
		{"no players in a team", func(in *input) { in.teamSize.Min = 0 }, matchmaking.ErrInvalidTeamSize},
		{"too many players in a team", func(in *input) { in.teamSize.Max = 51 }, matchmaking.ErrInvalidTeamSize},
		{"short lifetime", func(in *input) { in.lifetime = time.Millisecond }, matchmaking.ErrInvalidTicketLifetime},
		{"long lifetime", func(in *input) { in.lifetime = 2 * time.Hour }, matchmaking.ErrInvalidTicketLifetime},
		{"negative patience", func(in *input) { in.patience = -1 }, matchmaking.ErrInvalidPatience},
		{"patience as long as the lifetime", func(in *input) { in.patience = in.lifetime }, matchmaking.ErrInvalidPatience},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := input{name: "ranked", teams: exactly(2), teamSize: exactly(5), lifetime: time.Minute}
			tt.modify(&in)

			_, err := matchmaking.NewQueue(in.name, in.teams, in.teamSize, in.patience, in.lifetime)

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
			_, err := mustQueue(t, exactly(2), exactly(2)).NewTicket(tt.id, tt.players, nil, start)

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
	ticket, err := mustQueue(t, exactly(2), exactly(2)).NewTicket("1", players, nil, start)
	if err != nil {
		t.Fatalf("NewTicket: %v", err)
	}

	players[0] = "eve"
	ticket.Players()[1] = "eve"

	if got := ticket.Players(); !slices.Equal(got, []matchmaking.PlayerID{"ana", "bia"}) {
		t.Fatalf("players = %v, want [ana bia]", got)
	}
}
