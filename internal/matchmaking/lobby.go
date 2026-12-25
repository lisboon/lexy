package matchmaking

import "time"

type lobby struct {
	queue Queue
	now   time.Time
	lines map[Region][]*line
}

func (q Queue) lobby(waiting []*Ticket, now time.Time) *lobby {
	l := &lobby{queue: q, now: now, lines: make(map[Region][]*line)}
	byRegion := make(map[Region][]*Ticket)
	for _, ticket := range waiting {
		for _, region := range l.regionsOf(ticket) {
			byRegion[region] = append(byRegion[region], ticket)
		}
	}
	for region, tickets := range byRegion {
		l.lines[region] = q.lines(tickets)
	}
	return l
}

func (l *lobby) regionsOf(ticket *Ticket) []Region {
	return l.queue.regionsOf(ticket, l.now)
}

func (l *lobby) remove(ticket *Ticket) {
	for _, region := range l.regionsOf(ticket) {
		l.lines[region][len(ticket.players)].remove(ticket)
	}
}
