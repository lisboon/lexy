package matchmaking

import "errors"

var (
	ErrInvalidQueueName      = errors.New("matchmaking: queue name must have 1 to 128 visible ASCII characters")
	ErrInvalidTeams          = errors.New("matchmaking: queue must have 1 to 100 teams, with the minimum up to the maximum")
	ErrInvalidTeamSize       = errors.New("matchmaking: team must have 1 to 50 players, with the minimum up to the maximum")
	ErrInvalidTicketLifetime = errors.New("matchmaking: ticket lifetime must be between 1 second and 1 hour")
	ErrInvalidFillWait       = errors.New("matchmaking: fill wait must not be negative and must be shorter than the ticket lifetime")
	ErrInvalidTicketID       = errors.New("matchmaking: ticket id must have 1 to 128 visible ASCII characters")
	ErrInvalidPlayerID       = errors.New("matchmaking: player id must have 1 to 128 visible ASCII characters")
	ErrInvalidGroup          = errors.New("matchmaking: group must have at least one player, fit in a team and not repeat players")
	ErrTicketMatched         = errors.New("matchmaking: ticket already has a match")
	ErrTicketExpired         = errors.New("matchmaking: ticket expired")
)
