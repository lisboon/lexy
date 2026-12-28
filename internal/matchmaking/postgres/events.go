package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/lisboon/lexy/internal/matchmaking"
	"github.com/lisboon/lexy/internal/matchmaking/application"
	"github.com/lisboon/lexy/internal/matchmaking/postgres/db"
)

func (r *Repository) SendEvents(ctx context.Context, limit int32, publish application.PublishEvents) (int, error) {
	var found int
	var publishErr error
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		queries := db.New(tx)

		events, err := lockWaitingEvents(ctx, queries, limit)
		if err != nil || len(events) == 0 {
			return err
		}
		found = len(events)
		var accepted []application.MatchEvent
		accepted, publishErr = publish(ctx, events)
		return saveSentEvents(ctx, queries, accepted)
	})
	if err != nil {
		return 0, err
	}
	return found, publishErr
}

func (r *Repository) saveEvents(ctx context.Context, queries *db.Queries, eventType application.EventType, matchIDs []string) error {
	if !r.keepEvents || len(matchIDs) == 0 {
		return nil
	}
	if err := queries.InsertEvents(ctx, db.InsertEventsParams{MatchIds: matchIDs, Type: string(eventType)}); err != nil {
		return fmt.Errorf("insert events: %w", err)
	}
	return nil
}

func lockWaitingEvents(ctx context.Context, queries *db.Queries, limit int32) ([]application.MatchEvent, error) {
	rows, err := queries.LockWaitingEvents(ctx, limit)
	if err != nil {
		return nil, fmt.Errorf("lock waiting events: %w", err)
	}
	ids := make([]string, len(rows))
	for i, row := range rows {
		ids[i] = row.MatchID
	}
	groups, err := queries.ListTeams(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list teams: %w", err)
	}
	teams := make(map[string][][]matchmaking.PlayerID, len(rows))
	for _, group := range groups {
		teams[group.MatchID] = addToTeam(teams[group.MatchID], group.Team, toPlayers(group.PlayerIds))
	}

	events := make([]application.MatchEvent, len(rows))
	for i, row := range rows {
		events[i] = application.MatchEvent{
			Type: application.EventType(row.Type),
			Match: application.Match{
				ID:      matchmaking.MatchID(row.MatchID),
				Region:  matchmaking.Region(row.Region),
				Address: row.Address,
				Port:    row.Port,
				Teams:   teams[row.MatchID],
			},
			Queue: matchmaking.QueueName(row.Queue),
			Time:  row.CreatedAt,
		}
		if events[i].Type == application.EventFinished {
			events[i].Result = matchmaking.Result(row.Result)
		}
	}
	return events, nil
}

func saveSentEvents(ctx context.Context, queries *db.Queries, sent []application.MatchEvent) error {
	var rows db.SaveSentEventsParams
	for _, event := range sent {
		rows.MatchIds = append(rows.MatchIds, string(event.Match.ID))
		rows.Types = append(rows.Types, string(event.Type))
	}
	if err := queries.SaveSentEvents(ctx, rows); err != nil {
		return fmt.Errorf("save sent events: %w", err)
	}
	return nil
}
