package incident

import (
	"crypto/rand"
	"fmt"
)

// generateIncidentID creates a cryptographically random UUID v4.
func generateIncidentID() (string, error) {
	var identifier [16]byte

	if _, err := rand.Read(identifier[:]); err != nil {
		return "", err
	}

	// UUID version 4.
	identifier[6] = (identifier[6] & 0x0f) | 0x40

	// RFC UUID variant.
	identifier[8] = (identifier[8] & 0x3f) | 0x80

	return fmt.Sprintf(
		"%x-%x-%x-%x-%x",
		identifier[0:4],
		identifier[4:6],
		identifier[6:8],
		identifier[8:10],
		identifier[10:16],
	), nil
}
