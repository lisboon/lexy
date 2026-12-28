package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/lisboon/lexy/internal/matchmaking"
	"github.com/lisboon/lexy/internal/matchmaking/application"
	"github.com/lisboon/lexy/internal/matchmaking/postgres/db"
	"github.com/lisboon/lexy/internal/session"
)

var errClaimLost = errors.New("another instance has the match now")

func (r *Repository) ListFullRegions(ctx context.Context, fleet string, now time.Time) ([]matchmaking.Region, error) {
	rows, err := db.New(r.pool).ListFullRegions(ctx, db.ListFullRegionsParams{Fleet: fleet, Now: now})
	if err != nil {
		return nil, err
	}

	regions := make([]matchmaking.Region, len(rows))
	for i, region := range rows {
		regions[i] = matchmaking.Region(region)
	}
	return regions, nil
}

func (r *Repository) ClaimPendingSessions(ctx context.Context, region matchmaking.Region, now, until time.Time) ([]application.PendingSession, error) {
	queries := db.New(r.pool)
	claimed, err := queries.ClaimPendingSessions(ctx, db.ClaimPendingSessionsParams{Region: string(region), Now: now, ClaimedUntil: until})
	if err != nil || len(claimed) == 0 {
		return nil, err
	}

	ids := make([]string, len(claimed))
	for i, row := range claimed {
		ids[i] = row.ID
	}
	rows, err := queries.ListTeams(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list teams: %w", err)
	}
	teams, arrivals := make(map[string][][]string, len(claimed)), make(map[string][]time.Time, len(claimed))
	for _, row := range rows {
		teams[row.MatchID] = addToTeam(teams[row.MatchID], row.Team, row.PlayerIds)
		arrivals[row.MatchID] = append(arrivals[row.MatchID], row.CreatedAt)
	}

	pending := make([]application.PendingSession, len(claimed))
	for i, row := range claimed {
		pending[i] = application.PendingSession{
			Session:      session.Session{ID: session.ID(row.ID), Fleet: row.Fleet, Teams: teams[row.ID]},
			Queue:        matchmaking.QueueName(row.Queue),
			Arrivals:     arrivals[row.ID],
			FormedAt:     row.FormedAt,
			ClaimedUntil: row.ClaimedUntil,
		}
	}
	return pending, nil
}

func (r *Repository) SaveServer(ctx context.Context, pending application.PendingSession, server session.Server) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		queries := db.New(tx)

		saved, err := queries.SaveServer(ctx, db.SaveServerParams{
			ID:           string(pending.Session.ID),
			ClaimedUntil: pending.ClaimedUntil,
			Server:       server.Name,
			Address:      server.Address,
			Port:         server.Port,
		})
		if err != nil {
			return err
		}
		if saved == 0 {
			return errClaimLost
		}
		if err := queries.DeleteMatchedPlayers(ctx, string(pending.Session.ID)); err != nil {
			return fmt.Errorf("delete matched players: %w", err)
		}
		return r.saveEvents(ctx, queries, application.EventFormed, []string{string(pending.Session.ID)})
	})
}

func (r *Repository) UndoMatch(ctx context.Context, pending application.PendingSession, fullUntil, closesAt time.Time) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		queries := db.New(tx)

		id := string(pending.Session.ID)
		undone, err := queries.UndoMatch(ctx, db.UndoMatchParams{ID: id, ClaimedUntil: pending.ClaimedUntil, ClosesAt: closesAt})
		if err != nil {
			return err
		}
		if undone == 0 {
			return errClaimLost
		}
		if err := queries.ReleaseTickets(ctx, id); err != nil {
			return fmt.Errorf("release tickets: %w", err)
		}
		return queries.SaveFullRegion(ctx, db.SaveFullRegionParams{MatchID: id, Until: fullUntil})
	})
}

func (r *Repository) ReleaseForgottenMatches(ctx context.Context, queue matchmaking.QueueName, askedBefore, now time.Time) error {
	return db.New(r.pool).ReleaseForgottenMatches(ctx, db.ReleaseForgottenMatchesParams{Queue: string(queue), AskedBefore: askedBefore, Now: now})
}

func (r *Repository) ClaimOverdueSessions(ctx context.Context, region matchmaking.Region, now, until time.Time) ([]session.ID, error) {
	rows, err := db.New(r.pool).ClaimOverdueSessions(ctx, db.ClaimOverdueSessionsParams{Region: string(region), Now: now, ClaimedUntil: until})
	if err != nil {
		return nil, err
	}

	ids := make([]session.ID, len(rows))
	for i, id := range rows {
		ids[i] = session.ID(id)
	}
	return ids, nil
}

func (r *Repository) ListOpenSessions(ctx context.Context, region matchmaking.Region) ([]application.OpenSession, error) {
	rows, err := db.New(r.pool).ListOpenSessions(ctx, string(region))
	if err != nil {
		return nil, err
	}

	open := make([]application.OpenSession, len(rows))
	for i, row := range rows {
		open[i] = application.OpenSession{ID: session.ID(row.ID), Server: row.Server}
	}
	return open, nil
}

func (r *Repository) SaveLostMatches(ctx context.Context, ids []session.ID, now time.Time) ([]matchmaking.QueueName, error) {
	lost := make([]string, len(ids))
	for i, id := range ids {
		lost[i] = string(id)
	}
	var queues []matchmaking.QueueName
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		queries := db.New(tx)

		rows, err := queries.SaveLostMatches(ctx, db.SaveLostMatchesParams{Ids: lost, Now: now})
		if err != nil {
			return err
		}
		saved := make([]string, len(rows))
		for i, row := range rows {
			saved[i] = row.ID
			queues = append(queues, matchmaking.QueueName(row.Queue))
		}
		return r.saveEvents(ctx, queries, application.EventLost, saved)
	})
	if err != nil {
		return nil, err
	}
	return queues, nil
}

func (r *Repository) SaveClosedSession(ctx context.Context, id session.ID) error {
	return db.New(r.pool).SaveClosedSession(ctx, string(id))
}
