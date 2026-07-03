package projectstore

import (
	"crypto/sha256"
	"encoding/hex"
)

func ContentHash(markdown string) string {
	sum := sha256.Sum256([]byte(markdown))
	return hex.EncodeToString(sum[:])
}
