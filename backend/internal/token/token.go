// Package token generates opaque credentials and their database lookup keys.
package token

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
)

func New() (string, error) {
	var b [32]byte
	_, err := rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:]), err
}
func Digest(value string) []byte {
	sum := sha256.Sum256([]byte(value))
	return sum[:]
}
