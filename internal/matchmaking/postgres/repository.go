package postgres

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lisboon/lexy/internal/matchmaking"
	"github.com/lisboon/lexy/internal/matchmaking/application"
	"github.com/lisboon/lexy/internal/matchmaking/postgres/db"
)

type Repository struct {
	pool       *pgxpool.Pool
	owner      string
	keepEvents bool
}

func NewRepository(pool *pgxpool.Pool, keepEvents bool) *Repository {
	host, _ := os.Hostname()
	return &Repository{pool: pool, owner: host + "-" + rand.Text(), keepEvents: keepEvents}
}

func (r *Repository) CreateTicket(ctx context.Context, ticket *matchmaking.Ticket) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		queries := db.New(tx)

		created, err := insertTicket(ctx, queries, ticket)
		if err != nil {
			return fmt.Errorf("insert ticket: %w", err)
		}
		if !created {
			return checkRepeated(ctx, queries, ticket)
		}
		return reservePlayers(ctx, queries, ticket.Record())
	})
}

func (r *Repository) UpdateTicket(ctx context.Context, id matchmaking.TicketID, update func(*matchmaking.Ticket) error) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		queries := db.New(tx)

		row, err := queries.LockTicket(ctx, string(id))
		if err != nil {
			return ticketError(err)
		}
		ticket, err := toTicket(row)
		if err != nil {
			return err
		}
		if err := update(ticket); err != nil {
			return err
		}
		if ticket.Record().Status != matchmaking.StatusCancelled {
			return nil
		}
		if err := queries.CancelTicket(ctx, row.ID); err != nil {
			return err
		}
		return queries.DeleteWaitingPlayers(ctx, []string{row.ID})
	})
}

func (r *Repository) FindTicket(ctx context.Context, id matchmaking.TicketID) (*matchmaking.Ticket, error) {
	row, err := db.New(r.pool).GetTicket(ctx, string(id))
	if err != nil {
		return nil, ticketError(err)
	}
	return toTicket(row)
}

func (r *Repository) FindMatch(ctx context.Context, id matchmaking.TicketID) (application.Match, error) {
	rows, err := db.New(r.pool).ListMatchPlayers(ctx, string(id))
	if err != nil {
		return application.Match{}, err
	}

	if len(rows) == 0 {
		return application.Match{}, application.ErrMatchNotReady
	}

	var match application.Match
	for _, row := range rows {
		match.ID, match.Region = matchmaking.MatchID(row.MatchID), matchmaking.Region(row.Region)
		match.Address, match.Port = row.Address, row.Port
		match.Teams = addToTeam(match.Teams, row.Team, toPlayers(row.PlayerIds))
	}
	return match, nil
}

func (r *Repository) ListSettledTickets(ctx context.Context, ids []matchmaking.TicketID, now time.Time) ([]matchmaking.TicketID, error) {
	followed := make([]string, len(ids))
	for i, id := range ids {
		followed[i] = string(id)
	}
	rows, err := db.New(r.pool).ListSettledTickets(ctx, db.ListSettledTicketsParams{Ids: followed, Now: now})
	if err != nil {
		return nil, err
	}

	settled := make([]matchmaking.TicketID, len(rows))
	for i, id := range rows {
		settled[i] = matchmaking.TicketID(id)
	}
	return settled, nil
}

func (r *Repository) LeaseQueue(ctx context.Context, queue matchmaking.QueueName) (bool, error) {
	leased, err := db.New(r.pool).LeaseQueue(ctx, db.LeaseQueueParams{Queue: string(queue), Owner: r.owner})
	return leased == 1, err
}

func (r *Repository) ListWaitingTickets(ctx context.Context, queue matchmaking.QueueName, now time.Time) ([]*matchmaking.Ticket, error) {
	rows, err := db.New(r.pool).ListWaitingTickets(ctx, db.ListWaitingTicketsParams{Queue: string(queue), Now: now})
	if err != nil {
		return nil, err
	}

	tickets := make([]*matchmaking.Ticket, len(rows))
	for i, row := range rows {
		if tickets[i], err = toTicket(row); err != nil {
			return nil, err
		}
	}
	return tickets, nil
}

func (r *Repository) SaveMatches(ctx context.Context, queue matchmaking.Queue, matches []matchmaking.Match, now time.Time) ([]matchmaking.Match, error) {
	var saved []matchmaking.Match
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		queries := db.New(tx)

		waiting, err := queries.LockWaitingPlayers(ctx, db.LockWaitingPlayersParams{Ids: ticketIDsOf(matches), Now: now})
		if err != nil {
			return fmt.Errorf("lock waiting players: %w", err)
		}
		saved = completeMatches(matches, waiting)
		if len(saved) == 0 {
			return nil
		}
		return r.insertMatches(ctx, queries, queue, saved, now)
	})
	if err != nil {
		return nil, err
	}
	return saved, nil
}

func (r *Repository) FinishMatch(ctx context.Context, id matchmaking.MatchID, result matchmaking.Result, now time.Time) error {
	finished, err := r.saveResult(ctx, id, result, now)
	if err != nil || finished {
		return err
	}
	saved, err := db.New(r.pool).GetResult(ctx, string(id))
	if errors.Is(err, pgx.ErrNoRows) {
		return matchmaking.ErrMatchNotFound
	}
	if err != nil {
		return err
	}
	if matchmaking.Result(saved) != result {
		return matchmaking.ErrResultConflict
	}
	return nil
}

func (r *Repository) saveResult(ctx context.Context, id matchmaking.MatchID, result matchmaking.Result, now time.Time) (bool, error) {
	var finished int64
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		queries := db.New(tx)

		var err error
		finished, err = queries.FinishMatch(ctx, db.FinishMatchParams{ID: string(id), Result: []byte(result), FinishedAt: now})
		if err != nil || finished == 0 {
			return err
		}
		return r.saveEvents(ctx, queries, application.EventFinished, []string{string(id)})
	})
	return finished == 1, err
}

func (r *Repository) DeleteMatches(ctx context.Context, before time.Time, limit int32) (int64, error) {
	return db.New(r.pool).DeleteMatches(ctx, db.DeleteMatchesParams{Before: before, MaxMatches: limit})
}

func (r *Repository) DeleteUnmatchedTickets(ctx context.Context, before time.Time, limit int32) (int64, error) {
	return db.New(r.pool).DeleteUnmatchedTickets(ctx, db.DeleteUnmatchedTicketsParams{Before: before, MaxTickets: limit})
}

func insertTicket(ctx context.Context, queries *db.Queries, ticket *matchmaking.Ticket) (bool, error) {
	record := ticket.Record()
	signals, err := json.Marshal(record.Signals)
	if err != nil {
		return false, err
	}
	latencies, err := json.Marshal(record.Latencies)
	if err != nil {
		return false, err
	}
	inserted, err := queries.InsertTicket(ctx, db.InsertTicketParams{
		ID:        string(record.ID),
		Queue:     string(record.Queue),
		PlayerIds: fromPlayers(record.Players),
		Signals:   signals,
		Latencies: latencies,
		CreatedAt: record.CreatedAt,
		ExpiresAt: record.ExpiresAt,
	})
	return inserted == 1, err
}

func checkRepeated(ctx context.Context, queries *db.Queries, ticket *matchmaking.Ticket) error {
	row, err := queries.GetTicket(ctx, string(ticket.ID()))
	if err != nil {
		return err
	}
	existing, err := toTicket(row)
	if err != nil {
		return err
	}
	if !ticket.Repeats(existing) {
		return matchmaking.ErrTicketConflict
	}
	switch existing.Status(ticket.CreatedAt()) {
	case matchmaking.StatusCancelled:
		return matchmaking.ErrTicketCancelled
	case matchmaking.StatusExpired:
		return matchmaking.ErrTicketExpired
	}
	return nil
}

func reservePlayers(ctx context.Context, queries *db.Queries, record matchmaking.TicketRecord) error {
	players := fromPlayers(record.Players)
	err := queries.ReleaseExpiredPlayers(ctx, db.ReleaseExpiredPlayersParams{PlayerIds: players, Now: record.CreatedAt})
	if err != nil {
		return fmt.Errorf("release expired players: %w", err)
	}
	reserved, err := queries.InsertWaitingPlayers(ctx, db.InsertWaitingPlayersParams{TicketID: string(record.ID), PlayerIds: players})
	if err != nil {
		return fmt.Errorf("insert waiting players: %w", err)
	}
	if reserved != int64(len(players)) {
		return matchmaking.ErrPlayerWaiting
	}
	return nil
}

func ticketIDsOf(matches []matchmaking.Match) []string {
	var ids []string
	for _, match := range matches {
		for _, ticket := range slices.Concat(match.Teams...) {
			ids = append(ids, string(ticket.ID()))
		}
	}
	return ids
}

func completeMatches(matches []matchmaking.Match, waiting []string) []matchmaking.Match {
	players := make(map[string]int, len(waiting))
	for _, id := range waiting {
		players[id]++
	}
	return slices.DeleteFunc(slices.Clone(matches), func(match matchmaking.Match) bool {
		return slices.ContainsFunc(slices.Concat(match.Teams...), func(ticket *matchmaking.Ticket) bool {
			return players[string(ticket.ID())] != len(ticket.Players())
		})
	})
}

func (r *Repository) insertMatches(ctx context.Context, queries *db.Queries, queue matchmaking.Queue, matches []matchmaking.Match, now time.Time) error {
	rows := db.InsertMatchesParams{Queue: string(queue.Name()), FormedAt: now, Fleet: queue.Fleet()}
	needsServer := queue.Fleet() != ""
	if needsServer {
		closesAt := now.Add(queue.MaxDuration())
		rows.NextRequestAt, rows.ClosesAt = &now, &closesAt
	}
	var assigned db.AssignTicketsParams
	for _, match := range matches {
		id := rand.Text()
		rows.Ids = append(rows.Ids, id)
		rows.Regions = append(rows.Regions, string(match.Region))
		var team int16
		for _, tickets := range match.Teams {
			for _, ticket := range tickets {
				assigned.Ids = append(assigned.Ids, string(ticket.ID()))
				assigned.MatchIds = append(assigned.MatchIds, id)
				assigned.Teams = append(assigned.Teams, team)
			}
			team++
		}
	}

	if err := queries.InsertMatches(ctx, rows); err != nil {
		return fmt.Errorf("insert matches: %w", err)
	}
	if err := queries.AssignTickets(ctx, assigned); err != nil {
		return fmt.Errorf("assign tickets: %w", err)
	}
	if needsServer {
		return nil
	}
	if err := queries.DeleteWaitingPlayers(ctx, assigned.Ids); err != nil {
		return fmt.Errorf("delete waiting players: %w", err)
	}
	return r.saveEvents(ctx, queries, application.EventFormed, rows.Ids)
}

func toTicket(row db.Ticket) (*matchmaking.Ticket, error) {
	var signals map[matchmaking.Signal]float64
	if err := json.Unmarshal(row.Signals, &signals); err != nil {
		return nil, fmt.Errorf("read signals: %w", err)
	}
	var latencies map[matchmaking.Region]int
	if err := json.Unmarshal(row.Latencies, &latencies); err != nil {
		return nil, fmt.Errorf("read latencies: %w", err)
	}
	return matchmaking.RestoreTicket(matchmaking.TicketRecord{
		ID:        matchmaking.TicketID(row.ID),
		Queue:     matchmaking.QueueName(row.Queue),
		Players:   toPlayers(row.PlayerIds),
		Signals:   signals,
		Latencies: latencies,
		Status:    toStatus(row),
		CreatedAt: row.CreatedAt,
		ExpiresAt: row.ExpiresAt,
	}), nil
}

func toStatus(row db.Ticket) matchmaking.Status {
	switch {
	case row.MatchID != nil:
		return matchmaking.StatusMatched
	case row.Cancelled:
		return matchmaking.StatusCancelled
	default:
		return matchmaking.StatusWaiting
	}
}

func addToTeam[P any](teams [][]P, team int16, players []P) [][]P {
	if int(team) == len(teams) {
		teams = append(teams, nil)
	}
	teams[team] = append(teams[team], players...)
	return teams
}

func toPlayers(ids []string) []matchmaking.PlayerID {
	players := make([]matchmaking.PlayerID, len(ids))
	for i, id := range ids {
		players[i] = matchmaking.PlayerID(id)
	}
	return players
}

func fromPlayers(players []matchmaking.PlayerID) []string {
	ids := make([]string, len(players))
	for i, player := range players {
		ids[i] = string(player)
	}
	return ids
}

func ticketError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return matchmaking.ErrTicketNotFound
	}
	return err
}
