package matchmaking

const maxTokenLength = 128

type (
	QueueName string
	TicketID  string
	PlayerID  string
	MatchID   string
)

func NewTicketID(value string) (TicketID, error) {
	if !isToken(value) {
		return "", ErrInvalidTicketID
	}
	return TicketID(value), nil
}

func NewMatchID(value string) (MatchID, error) {
	if !isToken(value) {
		return "", ErrInvalidMatchID
	}
	return MatchID(value), nil
}

func isToken(value string) bool {
	if value == "" || len(value) > maxTokenLength {
		return false
	}
	for _, char := range []byte(value) {
		if char <= ' ' || char > '~' {
			return false
		}
	}
	return true
}
