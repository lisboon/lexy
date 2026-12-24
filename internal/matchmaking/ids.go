package matchmaking

const maxTokenLength = 128

type (
	QueueName string
	TicketID  string
	PlayerID  string
)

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
