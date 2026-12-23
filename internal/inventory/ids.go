package inventory

const maxTokenLength = 128

type (
	PlayerID string
	ItemID   string
	GrantID  string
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
