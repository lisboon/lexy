package matchmaking

import "errors"

var (
	ErrInvalidQueueName      = errors.New("matchmaking: queue name must have 1 to 128 visible ASCII characters")
	ErrInvalidTeams          = errors.New("matchmaking: queue must have 1 to 100 teams, with the minimum up to the maximum")
	ErrInvalidTeamSize       = errors.New("matchmaking: team must have 1 to 50 players, with the minimum up to the maximum")
	ErrInvalidTicketLifetime = errors.New("matchmaking: ticket lifetime must be between 1 second and 1 hour")
	ErrInvalidPatience       = errors.New("matchmaking: patience must not be negative and must be shorter than the ticket lifetime")
	ErrInvalidTicketID       = errors.New("matchmaking: ticket id must have 1 to 128 visible ASCII characters")
	ErrInvalidPlayerID       = errors.New("matchmaking: player id must have 1 to 128 visible ASCII characters")
	ErrInvalidGroup          = errors.New("matchmaking: group must have at least one player, fit in a team and not repeat players")
	ErrInvalidGoal           = errors.New("matchmaking: goal must have a signal, an ideal above zero, a limit not below it, and group bonuses only to balance teams")
	ErrMissingSignal         = errors.New("matchmaking: ticket must have a value for every signal used by the goals of the queue")
	ErrInvalidSignal         = errors.New("matchmaking: signal values must be between -1,000,000,000 and 1,000,000,000")
	ErrInvalidRegions        = errors.New("matchmaking: regions must have different names of 1 to 128 visible ASCII characters, an ideal above zero and a limit not below it")
	ErrInvalidFleet          = errors.New("matchmaking: fleet must have 1 to 63 lowercase letters, digits or hyphens, and comes with a maxDuration of 1 minute to 24 hours")
	ErrMissingLatency        = errors.New("matchmaking: ticket must have the latency to at least one region of the queue")
	ErrInvalidLatency        = errors.New("matchmaking: latency must be between 0 and 10,000 milliseconds")
	ErrTicketNotFound        = errors.New("matchmaking: ticket does not exist")
	ErrTicketConflict        = errors.New("matchmaking: ticket id was already used with other values")
	ErrPlayerWaiting         = errors.New("matchmaking: a player of the group is already waiting in another ticket")
	ErrTicketMatched         = errors.New("matchmaking: ticket already has a match")
	ErrTicketExpired         = errors.New("matchmaking: ticket expired")
	ErrTicketCancelled       = errors.New("matchmaking: ticket was cancelled")
)
