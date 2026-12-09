// Package id implements the identity port.
package id

import (
	"crypto/rand"
	"crypto/sha1"
	"encoding/hex"
	"fmt"

	portid "github.com/vinihss/quewe/services/quewe/internal/ports/id"
)

// Random generates 128-bit random identifiers as hex.
type Random struct{}

var _ portid.Generator = Random{}

// New returns a new identifier.
func (Random) New() string {
	var buf [16]byte
	_, _ = rand.Read(buf[:])
	return hex.EncodeToString(buf[:])
}

// ToUUID converts an arbitrary string to a deterministic UUID v5-like value
// (SHA-1 based). If the input is already UUID-shaped it is returned as-is.
//
// It is used for dev principals such as "owner-1" and for worker IDs that must
// satisfy UUID columns in the Postgres schema.
func ToUUID(s string) string {
	if len(s) == 36 && s[8] == '-' && s[13] == '-' && s[18] == '-' && s[23] == '-' {
		return s
	}
	h := sha1.Sum([]byte(s))
	hexStr := hex.EncodeToString(h[:])
	return fmt.Sprintf("%s-%s-%s-%s-%s",
		hexStr[0:8], hexStr[8:12], hexStr[12:16], hexStr[16:20], hexStr[20:32])
}
