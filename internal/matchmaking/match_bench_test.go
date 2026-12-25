package matchmaking_test

import (
	"testing"
	"time"

	"github.com/lisboon/lexy/internal/matchmaking"
)

func BenchmarkFormMatches(b *testing.B) {
	const waiting = 20_000
	fiveVersusFive := []matchmaking.Range{exactly(2), exactly(5)}
	squads := []matchmaking.Range{exactly(25), exactly(4)}
	tests := []struct {
		name  string
		queue []matchmaking.Range
		goals []matchmaking.Goal
	}{
		{"5v5", fiveVersusFive, []matchmaking.Goal{spread("skill", 200, 400), balance("skill", 20, 60)}},
		{"5v5 with an impossible goal", fiveVersusFive, []matchmaking.Goal{spread("skill", 1e6, 1e6), spread("playstyle", 1e-9, 1e-9)}},
		{"squads", squads, []matchmaking.Goal{balance("skill", 50, 200)}},
		{"squads with an impossible goal", squads, []matchmaking.Goal{balance("skill", 1e-6, 1e-6)}},
	}
	for _, tt := range tests {
		b.Run(tt.name, func(b *testing.B) {
			queue, err := matchmaking.NewQueue(matchmaking.Rules{
				Name: "ranked", Teams: tt.queue[0], TeamSize: tt.queue[1], Patience: 10 * time.Second, TicketLifetime: time.Minute, Goals: tt.goals,
			})
			if err != nil {
				b.Fatalf("NewQueue: %v", err)
			}
			for b.Loop() {
				b.StopTimer()
				tickets := manyTickets(b, queue, waiting, tt.queue[1].Max)
				b.StartTimer()
				queue.FormMatches(tickets, start.Add(time.Second))
			}
		})
	}
}

func manyTickets(b *testing.B, queue matchmaking.Queue, count, maxGroup int) []*matchmaking.Ticket {
	b.Helper()
	players := []matchmaking.PlayerID{"a", "b", "c", "d", "e"}
	tickets := make([]*matchmaking.Ticket, count)
	for i := range tickets {
		sent := signals{
			"skill":     1000 + 1000*float64(i*7919%count)/float64(count),
			"playstyle": float64(i*6101%count) / float64(count),
		}
		ticket, err := queue.NewTicket(matchmaking.TicketRequest{ID: "ticket", Players: players[:1+i/7%maxGroup], Signals: sent}, start)
		if err != nil {
			b.Fatalf("NewTicket: %v", err)
		}
		tickets[i] = ticket
	}
	return tickets
}
