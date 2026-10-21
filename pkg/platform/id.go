package platform

import (
	"crypto/rand"
	"encoding/hex"
)

// NewID returns a 32-char hex identifier (crypto/rand).
func NewID() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		panic("crypto/rand unavailable")
	}
	return hex.EncodeToString(buf)
}
