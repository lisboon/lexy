package matchmaking

import "time"

type lobby struct {
	regions map[*Ticket][]Region
	lines   map[Region][]*line
}

func (q Queue) lobby(waiting []*Ticket, now time.Time) *lobby {
	l := &lobby{regions: make(map[*Ticket][]Region, len(waiting)), lines: make(map[Region][]*line)}
	byRegion := make(map[Region][]*Ticket)
	for _, ticket := range waiting {
		l.regions[ticket] = q.regionsOf(ticket, now)
		for _, region := range l.regions[ticket] {
			byRegion[region] = append(byRegion[region], ticket)
		}
	}
	for region, tickets := range byRegion {
		l.lines[region] = q.lines(tickets)
	}
	return l
}

func (l *lobby) remove(ticket *Ticket) {
	for _, region := range l.regions[ticket] {
		l.lines[region][len(ticket.players)].remove(ticket)
	}
}
