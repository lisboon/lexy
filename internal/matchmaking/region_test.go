package matchmaking_test

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/lisboon/lexy/internal/matchmaking"
)

type latencies = map[matchmaking.Region]int

func regions(ideal, limit int, names ...matchmaking.Region) matchmaking.Regions {
	return matchmaking.Regions{Names: names, Ideal: ideal, Limit: limit}
}

func queueWithRegions(t *testing.T, teamSize matchmaking.Range, regions matchmaking.Regions) matchmaking.Queue {
	t.Helper()
	queue, err := matchmaking.NewQueue(matchmaking.Rules{
		Name: "ranked", Teams: exactly(2), TeamSize: teamSize, Patience: 10 * time.Second, TicketLifetime: time.Minute, Regions: regions,
	})
	if err != nil {
		t.Fatalf("NewQueue: %v", err)
	}
	return queue
}

func ticketWithLatencies(t *testing.T, queue matchmaking.Queue, id string, players int, sent latencies, createdAt time.Time) *matchmaking.Ticket {
	t.Helper()
	group := make([]matchmaking.PlayerID, players)
	for i := range group {
		group[i] = matchmaking.PlayerID(fmt.Sprint(id, "-", i))
	}
	ticket, err := queue.NewTicket(matchmaking.TicketRequest{ID: matchmaking.TicketID(id), Players: group, Latencies: sent}, createdAt)
	if err != nil {
		t.Fatalf("NewTicket: %v", err)
	}
	return ticket
}

func TestFormMatchesInARegion(t *testing.T) {
	type waiting struct {
		seconds   int
		latencies latencies
	}
	tests := []struct {
		name    string
		tickets []waiting
		want    string
	}{
		{"the region that both prefer", []waiting{{1, latencies{"sa": 20, "us": 70}}, {1, latencies{"sa": 30, "us": 75}}}, "sa: 0 v 1"},
		{"another region at the ideal", []waiting{{1, latencies{"sa": 20, "us": 80}}, {1, latencies{"us": 30, "sa": 81}}}, "us: 0 v 1"},
		{"nobody travels above the ideal before waiting", []waiting{{9, latencies{"sa": 20, "us": 81}}, {9, latencies{"us": 30, "sa": 81}}}, ""},
		{"who waited travels up to the limit", []waiting{{10, latencies{"sa": 20, "us": 160}}, {1, latencies{"us": 30, "sa": 160}}}, "us: 0 v 1"},
		{"who just arrived does not travel for who waited", []waiting{{10, latencies{"sa": 20, "us": 161}}, {1, latencies{"us": 30, "sa": 160}}}, ""},
		{"who waited does not hold a younger one that would travel", []waiting{{11, latencies{"sa": 20}}, {10, latencies{"us": 30, "sa": 160}}}, "sa: 0 v 1"},
		{"the best region is accepted even above the limit", []waiting{{1, latencies{"sa": 300, "us": 400}}, {1, latencies{"sa": 20}}}, "sa: 0 v 1"},
		{"two regions equally near are both the nearest", []waiting{{1, latencies{"sa": 200, "us": 200}}, {1, latencies{"us": 20}}}, "us: 0 v 1"},
		{"only the regions that the game sent", []waiting{{30, latencies{"sa": 20}}, {30, latencies{"us": 20}}}, ""},
		{"the nearest region of who waited longest", []waiting{{30, latencies{"sa": 60, "us": 50}}, {20, latencies{"sa": 10, "us": 70}}}, "us: 0 v 1"},
		{"a match in each region", []waiting{{4, latencies{"sa": 20}}, {3, latencies{"us": 20}}, {2, latencies{"us": 20}}, {1, latencies{"sa": 20}}}, "sa: 0 v 3 | us: 1 v 2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			queue := queueWithRegions(t, exactly(1), regions(80, 160, "sa", "us"))
			now := start.Add(time.Minute - time.Second)
			tickets := make([]*matchmaking.Ticket, len(tt.tickets))
			for i, ticket := range tt.tickets {
				tickets[i] = ticketWithLatencies(t, queue, fmt.Sprint(i), 1, ticket.latencies, now.Add(-time.Duration(ticket.seconds)*time.Second))
			}

			got := ""
			for i, match := range queue.FormMatches(tickets, now) {
				if i > 0 {
					got += " | "
				}
				got += string(match.Region) + ": " + describe([]matchmaking.Match{match})
			}

			if got != tt.want {
				t.Fatalf("matches = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestEveryPlayerAcceptsTheRegionOfTheMatch(t *testing.T) {
	names := []matchmaking.Region{"sa", "us", "eu", "ap"}
	queue := queueWithRegions(t, matchmaking.Range{Min: 1, Max: 3}, regions(80, 160, names...))
	now := start.Add(20 * time.Second)
	sent := make(map[*matchmaking.Ticket]latencies)
	for i := range 2_000 {
		measured := make(latencies)
		for j, region := range names {
			if (i+j)%5 > 0 {
				measured[region] = i * (j*61 + 79) % 401
			}
		}
		createdAt := now.Add(-time.Duration(i%19) * time.Second)
		sent[ticketWithLatencies(t, queue, fmt.Sprint(i), 1+i/7%3, measured, createdAt)] = measured
	}

	matches := queue.FormMatches(slices.Collect(maps.Keys(sent)), now)

	if len(matches) < 250 {
		t.Fatalf("matches = %d, want at least 250", len(matches))
	}
	matched := make(map[*matchmaking.Ticket]bool)
	for _, match := range matches {
		for _, ticket := range slices.Concat(match.Teams...) {
			if matched[ticket] {
				t.Fatalf("ticket %s has two matches", ticket.ID())
			}
			matched[ticket] = true
			accepted := 80
			if now.Sub(ticket.CreatedAt()) >= 10*time.Second {
				accepted = 160
			}
			latency, measured := sent[ticket][match.Region]
			if best := slices.Min(slices.Collect(maps.Values(sent[ticket]))); !measured || latency > max(accepted, best) {
				t.Fatalf("ticket %s plays in %s with %v, want at most %d", ticket.ID(), match.Region, sent[ticket], accepted)
			}
		}
	}
}

func TestNewQueueRejectsInvalidRegions(t *testing.T) {
	tests := map[string]matchmaking.Regions{
		"limit without regions":  regions(0, 160),
		"ideal without regions":  regions(80, 0),
		"empty name":             regions(80, 160, "sa", ""),
		"name with a space":      regions(80, 160, "south america"),
		"repeated region":        regions(80, 160, "sa", "us", "sa"),
		"no ideal":               regions(0, 160, "sa"),
		"limit below the ideal":  regions(80, 79, "sa"),
		"regions without values": regions(0, 0, "sa"),
	}
	for name, invalid := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := matchmaking.NewQueue(matchmaking.Rules{
				Name: "ranked", Teams: exactly(2), TeamSize: exactly(5), TicketLifetime: time.Minute, Regions: invalid,
			})

			if !errors.Is(err, matchmaking.ErrInvalidRegions) {
				t.Fatalf("err = %v, want %v", err, matchmaking.ErrInvalidRegions)
			}
		})
	}
}

func TestNewTicketKeepsTheLatenciesThatTheQueueUses(t *testing.T) {
	withRegions := queueWithRegions(t, exactly(1), regions(80, 160, "sa", "us"))
	tests := map[string]struct {
		queue matchmaking.Queue
		sent  latencies
		want  latencies
		err   error
	}{
		"every region":           {withRegions, latencies{"sa": 0, "us": 10_000}, latencies{"sa": 0, "us": 10_000}, nil},
		"unknown region":         {withRegions, latencies{"sa": 20, "mars": -1}, latencies{"sa": 20}, nil},
		"only unknown regions":   {withRegions, latencies{"mars": 20}, nil, matchmaking.ErrMissingLatency},
		"no latency":             {withRegions, nil, nil, matchmaking.ErrMissingLatency},
		"negative latency":       {withRegions, latencies{"sa": -1}, nil, matchmaking.ErrInvalidLatency},
		"too large":              {withRegions, latencies{"sa": 20, "us": 10_001}, nil, matchmaking.ErrInvalidLatency},
		"queue without regions":  {mustQueue(t, exactly(2), exactly(1)), latencies{"sa": 20}, latencies{}, nil},
		"nothing sent or needed": {mustQueue(t, exactly(2), exactly(1)), nil, latencies{}, nil},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			ticket, err := test.queue.NewTicket(matchmaking.TicketRequest{ID: "1", Players: []matchmaking.PlayerID{"ana"}, Latencies: test.sent}, start)

			if !errors.Is(err, test.err) {
				t.Fatalf("err = %v, want %v", err, test.err)
			}
			if err == nil && !maps.Equal(ticket.Record().Latencies, test.want) {
				t.Fatalf("latencies = %v, want %v", ticket.Record().Latencies, test.want)
			}
		})
	}
}

func TestFormMatchesAfterTheRegionsChange(t *testing.T) {
	before := queueWithRegions(t, exactly(1), regions(80, 160, "sa", "us"))
	after := queueWithRegions(t, exactly(1), regions(80, 160, "us"))
	tickets := []*matchmaking.Ticket{
		ticketWithLatencies(t, before, "only-the-old-region", 1, latencies{"sa": 20}, start),
		ticketWithLatencies(t, before, "both", 1, latencies{"sa": 20, "us": 150}, start),
		ticketWithLatencies(t, after, "new", 1, latencies{"us": 20}, start),
	}

	matches := after.FormMatches(tickets, start)

	if got := describe(matches); got != "both v new" || matches[0].Region != "us" {
		t.Fatalf("matches = %q, want \"both v new\" in us", got)
	}
}

func TestFullRegionsWaitForAServer(t *testing.T) {
	near := latencies{"sa": 20, "us": 130}
	tests := map[string]struct {
		waited time.Duration
		full   []matchmaking.Region
		want   string
	}{
		"the nearest is full and nobody travels at once": {time.Second, []matchmaking.Region{"sa"}, ""},
		"who waited travels":                             {10 * time.Second, []matchmaking.Region{"sa"}, "a v b"},
		"another region is full":                         {time.Second, []matchmaking.Region{"us"}, "a v b"},
		"every region is full":                           {10 * time.Second, []matchmaking.Region{"sa", "us"}, ""},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			queue := queueWithRegions(t, exactly(1), regions(80, 160, "sa", "us"))
			tickets := []*matchmaking.Ticket{ticketWithLatencies(t, queue, "a", 1, near, start), ticketWithLatencies(t, queue, "b", 1, near, start)}

			matches := queue.WithFullRegions(test.full).FormMatches(tickets, start.Add(test.waited))

			if got := describe(matches); got != test.want {
				t.Fatalf("matches = %q, want %q", got, test.want)
			}
			if len(matches) > 0 && slices.Contains(test.full, matches[0].Region) {
				t.Fatalf("region = %q, want one that is not full", matches[0].Region)
			}
		})
	}
}

func TestQueueWithoutRegionsCanBeFull(t *testing.T) {
	queue := mustQueue(t, exactly(2), exactly(1))
	tickets := waitingGroups(t, queue, 1, 1)

	if got := queue.Regions(); !slices.Equal(got, []matchmaking.Region{""}) {
		t.Fatalf("regions = %q, want one without a name", got)
	}
	if matches := queue.WithFullRegions(queue.Regions()).FormMatches(tickets, start); len(matches) != 0 {
		t.Fatalf("matches = %d while there is no server, want 0", len(matches))
	}
	if matches := queue.FormMatches(tickets, start); len(matches) != 1 {
		t.Fatalf("matches = %d, want 1", len(matches))
	}
}

func TestQueueKeepsItsOwnRegions(t *testing.T) {
	names := []matchmaking.Region{"sa"}
	queue := queueWithRegions(t, exactly(1), regions(80, 160, names...))

	names[0] = "us"

	if got := ticketWithLatencies(t, queue, "1", 1, latencies{"sa": 20}, start).Latency("sa"); got != 20 {
		t.Fatalf("latency = %d, want 20", got)
	}
}
