package application

import (
	"context"
	"fmt"
	"time"

	"github.com/lisboon/lexy/internal/matchmaking"
	"github.com/lisboon/lexy/internal/session"
)

const (
	closeClaim   = 30 * time.Second
	closeTimeout = 10 * time.Second
)

type OverdueSessions interface {
	LostMatches
	ClaimOverdueSessions(ctx context.Context, region matchmaking.Region, now, until time.Time) ([]session.ID, error)
	SaveClosedSession(ctx context.Context, id session.ID) error
}

type SessionCloser interface {
	Close(ctx context.Context, id session.ID) error
}

type CloseSessionsHandler struct {
	sessions OverdueSessions
	closer   SessionCloser
	now      func() time.Time
}

func NewCloseSessionsHandler(sessions OverdueSessions, closer SessionCloser, now func() time.Time) *CloseSessionsHandler {
	return &CloseSessionsHandler{sessions: sessions, closer: closer, now: now}
}

func (h *CloseSessionsHandler) Handle(ctx context.Context, region matchmaking.Region) error {
	overdue, err := h.claim(ctx, region)
	if err != nil {
		return fmt.Errorf("claim overdue sessions: %w", err)
	}
	return forEach(overdue, func(id session.ID) error { return h.close(ctx, id) })
}

func (h *CloseSessionsHandler) claim(ctx context.Context, region matchmaking.Region) ([]session.ID, error) {
	ctx, cancel := context.WithTimeout(ctx, databaseTimeout)
	defer cancel()
	now := h.now()
	return h.sessions.ClaimOverdueSessions(ctx, region, now, now.Add(closeClaim))
}

func (h *CloseSessionsHandler) close(ctx context.Context, id session.ID) error {
	ctx, cancel := context.WithTimeout(ctx, closeTimeout)
	defer cancel()
	if err := h.closer.Close(ctx, id); err != nil {
		return fmt.Errorf("close the server of %s: %w", id, err)
	}
	if _, err := h.sessions.SaveLostMatches(ctx, []session.ID{id}, h.now()); err != nil {
		return fmt.Errorf("save the lost match: %w", err)
	}
	if err := h.sessions.SaveClosedSession(ctx, id); err != nil {
		return fmt.Errorf("save the closed session: %w", err)
	}
	return nil
}
