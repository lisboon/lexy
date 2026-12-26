package application

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/lisboon/lexy/internal/matchmaking"
	"github.com/lisboon/lexy/internal/session"
)

const (
	serverTimeout  = 3 * time.Second
	openClaim      = 5 * time.Second
	giveUpAfter    = 15 * time.Second
	fullRegionRest = 5 * time.Second
	undoneDelay    = time.Minute
)

type PendingSession struct {
	Session      session.Session
	Queue        matchmaking.QueueName
	Arrivals     []time.Time
	FormedAt     time.Time
	ClaimedUntil time.Time
}

type PendingSessions interface {
	ClaimPendingSessions(ctx context.Context, region matchmaking.Region, now, until time.Time) ([]PendingSession, error)
	SaveServer(ctx context.Context, pending PendingSession, server session.Server) error
	UndoMatch(ctx context.Context, pending PendingSession, fullUntil, closesAt time.Time) error
}

type SessionOpener interface {
	Open(ctx context.Context, opened session.Session) (session.Server, error)
}

type OpenSessionsHandler struct {
	sessions PendingSessions
	opener   SessionOpener
	now      func() time.Time
}

func NewOpenSessionsHandler(sessions PendingSessions, opener SessionOpener, now func() time.Time) *OpenSessionsHandler {
	return &OpenSessionsHandler{sessions: sessions, opener: opener, now: now}
}

func (h *OpenSessionsHandler) Handle(ctx context.Context, region matchmaking.Region) error {
	claimed, err := h.claim(ctx, region)
	if err != nil {
		return fmt.Errorf("claim pending sessions: %w", err)
	}
	return forEach(claimed, func(pending PendingSession) error { return h.open(ctx, pending) })
}

func (h *OpenSessionsHandler) claim(ctx context.Context, region matchmaking.Region) ([]PendingSession, error) {
	ctx, cancel := context.WithTimeout(ctx, databaseTimeout)
	defer cancel()
	now := h.now()
	return h.sessions.ClaimPendingSessions(ctx, region, now, now.Add(openClaim))
}

func (h *OpenSessionsHandler) open(ctx context.Context, pending PendingSession) error {
	server, err := h.ask(ctx, pending.Session)
	if err == nil {
		return h.save(ctx, pending, server)
	}
	if !errors.Is(err, session.ErrNoServer) && h.now().Sub(pending.FormedAt) < giveUpAfter {
		return fmt.Errorf("ask for a server: %w", err)
	}
	if err := h.undo(ctx, pending); err != nil {
		return err
	}
	return fmt.Errorf("the players went back to the queue: fleet %q: %w", pending.Session.Fleet, err)
}

func (h *OpenSessionsHandler) ask(ctx context.Context, opened session.Session) (session.Server, error) {
	ctx, cancel := context.WithTimeout(ctx, serverTimeout)
	defer cancel()
	return h.opener.Open(ctx, opened)
}

func (h *OpenSessionsHandler) save(ctx context.Context, pending PendingSession, server session.Server) error {
	ctx, cancel := context.WithTimeout(ctx, databaseTimeout)
	defer cancel()
	if err := h.sessions.SaveServer(ctx, pending, server); err != nil {
		return fmt.Errorf("save the server: %w", err)
	}
	return nil
}

func (h *OpenSessionsHandler) undo(ctx context.Context, pending PendingSession) error {
	ctx, cancel := context.WithTimeout(ctx, databaseTimeout)
	defer cancel()
	now := h.now()
	if err := h.sessions.UndoMatch(ctx, pending, now.Add(fullRegionRest), now.Add(undoneDelay)); err != nil {
		return fmt.Errorf("undo the match: %w", err)
	}
	return nil
}
