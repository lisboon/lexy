package matchmaking

type lineup struct {
	first *Ticket
	teams []Team
	spare []*Ticket
	goals []Goal
}

func (l *lineup) meets(overdue bool) bool {
	for _, goal := range l.goals {
		if _, _, difference := goal.compare(l.teams); difference > goal.accepted(overdue) {
			return false
		}
	}
	return true
}

func (l *lineup) improve() bool {
	strongest, weakest, best := l.worst()
	var from, to **Ticket
	try := func(a, b **Ticket) {
		*a, *b = *b, *a
		if _, _, imbalance := l.worst(); imbalance < best {
			best, from, to = imbalance, a, b
		}
		*a, *b = *b, *a
	}
	eachSwap(strongest, weakest, nil, try)
	eachSwap(strongest, l.spare, l.first, try)
	eachSwap(weakest, l.spare, l.first, try)
	if from == nil {
		return false
	}
	*from, *to = *to, *from
	return true
}

func eachSwap(a, b []*Ticket, fixed *Ticket, try func(a, b **Ticket)) {
	for i := range a {
		for j := range b {
			if a[i] != fixed && len(a[i].players) == len(b[j].players) {
				try(&a[i], &b[j])
			}
		}
	}
}

func (l *lineup) worst() (strongest, weakest Team, imbalance float64) {
	imbalance = -1
	for _, goal := range l.goals {
		strong, weak, difference := goal.compare(l.teams)
		if difference/goal.Ideal > imbalance {
			strongest, weakest, imbalance = strong, weak, difference/goal.Ideal
		}
	}
	return strongest, weakest, imbalance
}
