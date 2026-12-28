package application

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/lisboon/lexy/internal/matchmaking"
	"github.com/lisboon/lexy/internal/session"
)

const listTimeout = 10 * time.Second

var errNoServers = errors.New("the cluster shows no game server, not even a free one: check its namespace")

type OpenSession struct {
	ID     session.ID
	Server string
}

type LostMatches interface {
	SaveLostMatches(ctx context.Context, ids []session.ID, now time.Time) ([]matchmaking.QueueName, error)
}

type OpenSessions interface {
	LostMatches
	ListOpenSessions(ctx context.Context, region matchmaking.Region) ([]OpenSession, error)
}

type ServerLister interface {
	ListServers(ctx context.Context) ([]string, error)
}

type FindLostMatchesHandler struct {
	sessions OpenSessions
	lister   ServerLister
	now      func() time.Time
}

func NewFindLostMatchesHandler(sessions OpenSessions, lister ServerLister, now func() time.Time) *FindLostMatchesHandler {
	return &FindLostMatchesHandler{sessions: sessions, lister: lister, now: now}
}

func (h *FindLostMatchesHandler) Handle(ctx context.Context, region matchmaking.Region) error {
	open, err := h.listOpen(ctx, region)
	if err != nil {
		return fmt.Errorf("list open sessions: %w", err)
	}
	if len(open) == 0 {
		return nil
	}
	servers, err := h.listServers(ctx)
	if err != nil {
		return fmt.Errorf("list the servers: %w", err)
	}
	if len(servers) == 0 {
		return errNoServers
	}
	return h.saveLost(ctx, missing(open, servers))
}

func (h *FindLostMatchesHandler) listOpen(ctx context.Context, region matchmaking.Region) ([]OpenSession, error) {
	ctx, cancel := context.WithTimeout(ctx, databaseTimeout)
	defer cancel()
	return h.sessions.ListOpenSessions(ctx, region)
}

func (h *FindLostMatchesHandler) listServers(ctx context.Context) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, listTimeout)
	defer cancel()
	return h.lister.ListServers(ctx)
}

func (h *FindLostMatchesHandler) saveLost(ctx context.Context, lost []session.ID) error {
	if len(lost) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, databaseTimeout)
	defer cancel()
	if _, err := h.sessions.SaveLostMatches(ctx, lost, h.now()); err != nil {
		return fmt.Errorf("save lost matches: %w", err)
	}
	return nil
}

func missing(open []OpenSession, servers []string) []session.ID {
	running := slices.Sorted(slices.Values(servers))
	var lost []session.ID
	for _, opened := range open {
		if _, found := slices.BinarySearch(running, opened.Server); !found {
			lost = append(lost, opened.ID)
		}
	}
	return lost
}
