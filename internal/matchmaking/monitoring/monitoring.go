package monitoring

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/VictoriaMetrics/metrics"

	"github.com/lisboon/lexy/internal/matchmaking"
	"github.com/lisboon/lexy/internal/matchmaking/application"
	"github.com/lisboon/lexy/internal/session"
)

var waitBuckets = []float64{1, 2, 5, 10, 20, 30, 60, 120, 300, 600}

type Storage interface {
	application.WaitingTickets
	application.PendingSessions
	application.OverdueSessions
	application.OpenSessions
}

type watchedStorage struct {
	Storage
	set *metrics.Set
	now func() time.Time
}

func WatchStorage(storage Storage, set *metrics.Set, now func() time.Time) Storage {
	return &watchedStorage{Storage: storage, set: set, now: now}
}

func (s *watchedStorage) LeaseQueue(ctx context.Context, queue matchmaking.QueueName) (bool, error) {
	leased, err := s.Storage.LeaseQueue(ctx, queue)
	if !leased {
		s.showLine(queue, 0, 0)
	}
	return leased, err
}

func (s *watchedStorage) ListWaitingTickets(ctx context.Context, queue matchmaking.QueueName, now time.Time) ([]*matchmaking.Ticket, error) {
	tickets, err := s.Storage.ListWaitingTickets(ctx, queue, now)
	if err != nil {
		return nil, err
	}
	var longestWait time.Duration
	if len(tickets) > 0 {
		longestWait = now.Sub(tickets[0].CreatedAt())
	}
	s.showLine(queue, len(tickets), longestWait)
	return tickets, nil
}

func (s *watchedStorage) SaveMatches(ctx context.Context, queue matchmaking.Queue, matches []matchmaking.Match, now time.Time) ([]matchmaking.Match, error) {
	saved, err := s.Storage.SaveMatches(ctx, queue, matches, now)
	if err != nil || queue.Fleet() != "" {
		return saved, err
	}
	for _, match := range saved {
		var arrivals []time.Time
		for _, team := range match.Teams {
			for _, ticket := range team {
				arrivals = append(arrivals, ticket.CreatedAt())
			}
		}
		s.countMatch(queue.Name(), arrivals)
	}
	return saved, nil
}

func (s *watchedStorage) SaveServer(ctx context.Context, pending application.PendingSession, server session.Server) error {
	if err := s.Storage.SaveServer(ctx, pending, server); err != nil {
		return err
	}
	s.countMatch(pending.Queue, pending.Arrivals)
	return nil
}

func (s *watchedStorage) SaveLostMatches(ctx context.Context, ids []session.ID, now time.Time) ([]matchmaking.QueueName, error) {
	queues, err := s.Storage.SaveLostMatches(ctx, ids, now)
	for _, queue := range queues {
		s.set.GetOrCreateCounter(fmt.Sprintf("lexy_lost_matches_total{queue=%q}", queue)).Inc()
	}
	return queues, err
}

func (s *watchedStorage) showLine(queue matchmaking.QueueName, tickets int, longestWait time.Duration) {
	s.set.GetOrCreateGauge(fmt.Sprintf("lexy_waiting_tickets{queue=%q}", queue), nil).Set(float64(tickets))
	s.set.GetOrCreateGauge(fmt.Sprintf("lexy_longest_wait_seconds{queue=%q}", queue), nil).Set(longestWait.Seconds())
}

func (s *watchedStorage) countMatch(queue matchmaking.QueueName, arrivals []time.Time) {
	s.set.GetOrCreateCounter(fmt.Sprintf("lexy_matches_total{queue=%q}", queue)).Inc()
	waits := s.set.GetOrCreatePrometheusHistogramExt(fmt.Sprintf("lexy_ticket_wait_seconds{queue=%q}", queue), waitBuckets)
	for _, arrival := range arrivals {
		waits.Update(s.now().Sub(arrival).Seconds())
	}
}

func ShowLifetime(set *metrics.Set, queue matchmaking.Queue) {
	set.GetOrCreateGauge(fmt.Sprintf("lexy_ticket_lifetime_seconds{queue=%q}", queue.Name()), nil).Set(queue.TicketLifetime().Seconds())
}

type watchedOpener struct {
	application.SessionOpener
	set    *metrics.Set
	region matchmaking.Region
}

func WatchOpener(opener application.SessionOpener, set *metrics.Set, region matchmaking.Region) application.SessionOpener {
	return &watchedOpener{SessionOpener: opener, set: set, region: region}
}

func (o *watchedOpener) Open(ctx context.Context, opened session.Session) (session.Server, error) {
	server, err := o.SessionOpener.Open(ctx, opened)
	o.set.GetOrCreateCounter(fmt.Sprintf("lexy_server_requests_total{region=%q,fleet=%q,result=%q}", o.region, opened.Fleet, resultOf(err))).Inc()
	return server, err
}

func resultOf(err error) string {
	switch {
	case err == nil:
		return "given"
	case errors.Is(err, session.ErrNoServer):
		return "full"
	default:
		return "failed"
	}
}
