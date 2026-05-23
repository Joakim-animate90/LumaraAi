package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"

	"golang.org/x/crypto/argon2"
)

// GenerateRefreshToken returns a 256-bit opaque token, base64url-encoded.
func GenerateRefreshToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// HashRefreshToken hashes the token with argon2id and a per-deployment pepper.
// Pepper is passed in (loaded from secret) so rotation does not require a re-hash.
func HashRefreshToken(token string, pepper []byte) string {
	// argon2id params tuned for short tokens: 64MB, 1 iteration, 4 lanes
	salt := []byte("lumara-refresh") // fixed; token entropy is high
	key := argon2.IDKey([]byte(token), append(salt, pepper...), 1, 64*1024, 4, 32)
	return hex.EncodeToString(key)
}

func VerifyRefreshToken(token, hashHex string, pepper []byte) error {
	want, err := hex.DecodeString(hashHex)
	if err != nil {
		return err
	}
	salt := []byte("lumara-refresh")
	got := argon2.IDKey([]byte(token), append(salt, pepper...), 1, 64*1024, 4, 32)
	if subtle.ConstantTimeCompare(want, got) != 1 {
		return errors.New("refresh mismatch")
	}
	return nil
}
