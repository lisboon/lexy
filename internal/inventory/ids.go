package inventory

const maxTokenLength = 128

type (
	PlayerID      string
	ItemID        string
	TransactionID string
)

func NewPlayerID(value string) (PlayerID, error) {
	if !isToken(value) {
		return "", ErrInvalidPlayerID
	}
	return PlayerID(value), nil
}

func NewItemID(value string) (ItemID, error) {
	if !isToken(value) {
		return "", ErrInvalidItemID
	}
	return ItemID(value), nil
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
