package matchmaking_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/lisboon/lexy/internal/matchmaking"
)

func record() matchmaking.TicketRecord {
	return matchmaking.TicketRecord{
		ID:        "1",
		Queue:     "ranked",
		Players:   []matchmaking.PlayerID{"a", "b"},
		Signals:   map[matchmaking.Signal]float64{"skill": 25},
		Latencies: map[matchmaking.Region]int{"sa": 20},
		Status:    matchmaking.StatusMatched,
		CreatedAt: start,
		ExpiresAt: start.Add(time.Minute),
	}
}

func TestRestoredTicketKeepsItsRecord(t *testing.T) {
	ticket := matchmaking.RestoreTicket(record())

	if got := ticket.Record(); !reflect.DeepEqual(got, record()) {
		t.Fatalf("record = %+v, want %+v", got, record())
	}
	if got := ticket.Status(start.Add(time.Hour)); got != matchmaking.StatusMatched {
		t.Fatalf("status = %v, want %v", got, matchmaking.StatusMatched)
	}
}

func TestChangingARecordDoesNotChangeTheTicket(t *testing.T) {
	source := record()
	ticket := matchmaking.RestoreTicket(source)

	source.Players[0], source.Signals["skill"], source.Latencies["sa"] = "z", 0, 0
	exported := ticket.Record()
	exported.Players[0], exported.Signals["skill"], exported.Latencies["sa"] = "z", 0, 0

	if got := ticket.Record(); !reflect.DeepEqual(got, record()) {
		t.Fatalf("record = %+v, want %+v", got, record())
	}
}

func TestTicketRepeatsOnlyTheSameRequest(t *testing.T) {
	tests := map[string]struct {
		modify func(*matchmaking.TicketRecord)
		want   bool
	}{
		"sent later":     {func(r *matchmaking.TicketRecord) { r.CreatedAt = start.Add(time.Second) }, true},
		"other status":   {func(r *matchmaking.TicketRecord) { r.Status = matchmaking.StatusWaiting }, true},
		"other id":       {func(r *matchmaking.TicketRecord) { r.ID = "2" }, false},
		"other queue":    {func(r *matchmaking.TicketRecord) { r.Queue = "casual" }, false},
		"other players":  {func(r *matchmaking.TicketRecord) { r.Players[1] = "c" }, false},
		"other signals":  {func(r *matchmaking.TicketRecord) { r.Signals["skill"] = 26 }, false},
		"missing signal": {func(r *matchmaking.TicketRecord) { r.Signals = nil }, false},
		"other latency":  {func(r *matchmaking.TicketRecord) { r.Latencies["sa"] = 21 }, false},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			other := record()
			test.modify(&other)

			if got := matchmaking.RestoreTicket(record()).Repeats(matchmaking.RestoreTicket(other)); got != test.want {
				t.Fatalf("Repeats = %v, want %v", got, test.want)
			}
		})
	}
}

func TestNewMatchIDRejectsInvalidValues(t *testing.T) {
	for _, value := range []string{"", "a b", "a\x00", strings.Repeat("a", 129)} {
		if _, err := matchmaking.NewMatchID(value); !errors.Is(err, matchmaking.ErrInvalidMatchID) {
			t.Errorf("NewMatchID(%q) = %v, want %v", value, err, matchmaking.ErrInvalidMatchID)
		}
	}
	if id, err := matchmaking.NewMatchID("a"); id != "a" || err != nil {
		t.Errorf("NewMatchID = %q, %v, want a", id, err)
	}
}

func TestNewTicketIDRejectsInvalidValues(t *testing.T) {
	for _, value := range []string{"", "a b", strings.Repeat("a", 129)} {
		if _, err := matchmaking.NewTicketID(value); !errors.Is(err, matchmaking.ErrInvalidTicketID) {
			t.Errorf("NewTicketID(%q) = %v, want %v", value, err, matchmaking.ErrInvalidTicketID)
		}
	}
	if id, err := matchmaking.NewTicketID("a"); id != "a" || err != nil {
		t.Errorf("NewTicketID = %q, %v, want a", id, err)
	}
}
