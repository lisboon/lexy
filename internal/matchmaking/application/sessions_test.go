package application_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/lisboon/lexy/internal/matchmaking"
	"github.com/lisboon/lexy/internal/matchmaking/application"
	"github.com/lisboon/lexy/internal/session"
)

var errCluster = errors.New("cluster failure")

type fakeSessions struct {
	pending   []application.PendingSession
	overdue   []session.ID
	region    matchmaking.Region
	claimed   time.Duration
	saved     []session.Server
	undone    []session.ID
	fullUntil time.Time
	closed    []session.ID
	claimErr  error
	saveErr   error
}

func (f *fakeSessions) ClaimPendingSessions(_ context.Context, region matchmaking.Region, now, until time.Time) ([]application.PendingSession, error) {
	f.region, f.claimed = region, until.Sub(now)
	return f.pending, f.claimErr
}

func (f *fakeSessions) SaveServer(_ context.Context, _ application.PendingSession, server session.Server) error {
	f.saved = append(f.saved, server)
	return f.saveErr
}

func (f *fakeSessions) UndoMatch(_ context.Context, pending application.PendingSession, fullUntil, _ time.Time) error {
	f.undone, f.fullUntil = append(f.undone, pending.Session.ID), fullUntil
	return f.saveErr
}

func (f *fakeSessions) ClaimOverdueSessions(_ context.Context, region matchmaking.Region, now, until time.Time) ([]session.ID, error) {
	f.region, f.claimed = region, until.Sub(now)
	return f.overdue, f.claimErr
}

func (f *fakeSessions) SaveClosedSession(_ context.Context, id session.ID) error {
	f.closed = append(f.closed, id)
	return f.saveErr
}

type fakeCluster struct {
	err   error
	limit time.Duration
}

func (f *fakeCluster) Open(ctx context.Context, opened session.Session) (session.Server, error) {
	f.limit = remaining(ctx)
	return session.Server{Name: "server-of-" + string(opened.ID)}, f.err
}

func (f *fakeCluster) Close(ctx context.Context, _ session.ID) error {
	f.limit = remaining(ctx)
	return f.err
}

func remaining(ctx context.Context) time.Duration {
	deadline, _ := ctx.Deadline()
	return time.Until(deadline)
}

func TestOpenSessions(t *testing.T) {
	tests := map[string]struct {
		age      time.Duration
		cluster  error
		sessions fakeSessions
		saved    bool
		undone   bool
		want     error
	}{
		"a server is free":       {0, nil, fakeSessions{}, true, false, nil},
		"no server is free":      {0, session.ErrNoServer, fakeSessions{}, false, true, session.ErrNoServer},
		"no answer":              {14 * time.Second, errCluster, fakeSessions{}, false, false, errCluster},
		"no answer for too long": {15 * time.Second, errCluster, fakeSessions{}, false, true, errCluster},
		"a late answer is used":  {time.Hour, nil, fakeSessions{}, true, false, nil},
		"claim failure":          {0, nil, fakeSessions{claimErr: errDatabase}, false, false, errDatabase},
		"save failure":           {0, nil, fakeSessions{saveErr: errDatabase}, true, false, errDatabase},
		"undo failure":           {0, session.ErrNoServer, fakeSessions{saveErr: errDatabase}, false, true, errDatabase},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			sessions, cluster := test.sessions, &fakeCluster{err: test.cluster}
			if sessions.claimErr == nil {
				sessions.pending = []application.PendingSession{{Session: session.Session{ID: "match"}, FormedAt: start.Add(-test.age)}}
			}

			err := application.NewOpenSessionsHandler(&sessions, cluster, now).Handle(t.Context(), "sa-east")

			if !errors.Is(err, test.want) || sessions.region != "sa-east" {
				t.Fatalf("err = %v in %q, want %v in sa-east", err, sessions.region, test.want)
			}
			if saved := len(sessions.saved) == 1 && sessions.saved[0].Name == "server-of-match"; saved != test.saved {
				t.Errorf("saved = %v, want %v", sessions.saved, test.saved)
			}
			if undone := len(sessions.undone) == 1; undone != test.undone {
				t.Errorf("undone = %v, want %v", sessions.undone, test.undone)
			}
			if test.undone && !sessions.fullUntil.Equal(start.Add(5*time.Second)) {
				t.Errorf("the region rests until %v, want 5 seconds", sessions.fullUntil)
			}
			if cluster.limit >= sessions.claimed {
				t.Errorf("a request can last %v, longer than its claim of %v", cluster.limit, sessions.claimed)
			}
		})
	}
}

func TestCloseSessions(t *testing.T) {
	tests := map[string]struct {
		cluster  error
		sessions fakeSessions
		closed   int
		want     error
	}{
		"closed":          {nil, fakeSessions{}, 1, nil},
		"cluster failure": {errCluster, fakeSessions{}, 0, errCluster},
		"claim failure":   {nil, fakeSessions{claimErr: errDatabase}, 0, errDatabase},
		"save failure":    {nil, fakeSessions{saveErr: errDatabase}, 1, errDatabase},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			sessions, cluster := test.sessions, &fakeCluster{err: test.cluster}
			if sessions.claimErr == nil {
				sessions.overdue = []session.ID{"match"}
			}

			err := application.NewCloseSessionsHandler(&sessions, cluster, now).Handle(t.Context(), "sa-east")

			if !errors.Is(err, test.want) || len(sessions.closed) != test.closed || sessions.region != "sa-east" {
				t.Fatalf("closed = %v in %q, err = %v, want %d and %v", sessions.closed, sessions.region, err, test.closed, test.want)
			}
			if cluster.limit >= sessions.claimed {
				t.Errorf("a request can last %v, longer than its claim of %v", cluster.limit, sessions.claimed)
			}
		})
	}
}
