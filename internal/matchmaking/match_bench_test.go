package matchmaking_test

import (
	"testing"
	"time"

	"github.com/lisboon/lexy/internal/matchmaking"
)

var benchmarkRegions = []matchmaking.Region{"0", "1", "2", "3", "4", "5", "6"}

func BenchmarkFormMatches(b *testing.B) {
	const waiting = 20_000
	fiveVersusFive := []matchmaking.Range{exactly(2), exactly(5)}
	squads := []matchmaking.Range{exactly(25), exactly(4)}
	tests := []struct {
		name  string
		queue []matchmaking.Range
		goals []matchmaking.Goal
		names []matchmaking.Region
	}{
		{"5v5", fiveVersusFive, []matchmaking.Goal{spread("skill", 200, 400), balance("skill", 20, 60)}, nil},
		{"5v5 in 7 regions", fiveVersusFive, []matchmaking.Goal{spread("skill", 200, 400), balance("skill", 20, 60)}, benchmarkRegions},
		{"5v5 with an impossible goal", fiveVersusFive, []matchmaking.Goal{spread("skill", 1e6, 1e6), spread("playstyle", 1e-9, 1e-9)}, nil},
		{"5v5 in 7 regions with an impossible goal", fiveVersusFive, []matchmaking.Goal{spread("skill", 1e6, 1e6), spread("playstyle", 1e-9, 1e-9)}, benchmarkRegions},
		{"squads", squads, []matchmaking.Goal{balance("skill", 50, 200)}, nil},
		{"squads with an impossible goal", squads, []matchmaking.Goal{balance("skill", 1e-6, 1e-6)}, nil},
	}
	for _, tt := range tests {
		b.Run(tt.name, func(b *testing.B) {
			var where matchmaking.Regions
			if tt.names != nil {
				where = regions(80, 160, tt.names...)
			}
			queue, err := matchmaking.NewQueue(matchmaking.Rules{
				Name: "ranked", Teams: tt.queue[0], TeamSize: tt.queue[1], Patience: 10 * time.Second, TicketLifetime: time.Minute, Goals: tt.goals, Regions: where,
			})
			if err != nil {
				b.Fatalf("NewQueue: %v", err)
			}
			for b.Loop() {
				b.StopTimer()
				tickets := manyTickets(b, queue, tt.names, waiting, tt.queue[1].Max)
				b.StartTimer()
				queue.FormMatches(tickets, start.Add(time.Second))
			}
		})
	}
}

func manyTickets(b *testing.B, queue matchmaking.Queue, names []matchmaking.Region, count, maxGroup int) []*matchmaking.Ticket {
	b.Helper()
	players := []matchmaking.PlayerID{"a", "b", "c", "d", "e"}
	tickets := make([]*matchmaking.Ticket, count)
	for i := range tickets {
		sent := signals{
			"skill":     1000 + 1000*float64(i*7919%count)/float64(count),
			"playstyle": float64(i*6101%count) / float64(count),
		}
		var distances latencies
		if len(names) > 0 {
			distances = make(latencies, len(names))
		}
		for j, region := range names {
			distances[region] = 20 + 45*((i+j)%len(names))
		}
		ticket, err := queue.NewTicket(matchmaking.TicketRequest{ID: "ticket", Players: players[:1+i/7%maxGroup], Signals: sent, Latencies: distances}, start)
		if err != nil {
			b.Fatalf("NewTicket: %v", err)
		}
		tickets[i] = ticket
	}
	return tickets
}
