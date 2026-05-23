package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"time"
)

// OAuthState is a signed, short-lived value carried in the OAuth `state` param
// to defeat CSRF and verify the round-trip.
type OAuthState struct {
	Nonce     string `json:"n"`
	Provider  string `json:"p"`
	ReturnTo  string `json:"r,omitempty"`
	LinkToUID string `json:"l,omitempty"` // for account linking
	IssuedAt  int64  `json:"t"`
}

func NewOAuthState(provider, returnTo, linkUID string) *OAuthState {
	n := make([]byte, 16)
	_, _ = rand.Read(n)
	return &OAuthState{
		Nonce:     base64.RawURLEncoding.EncodeToString(n),
		Provider:  provider,
		ReturnTo:  returnTo,
		LinkToUID: linkUID,
		IssuedAt:  time.Now().Unix(),
	}
}

func (s *OAuthState) Sign(secret []byte) string {
	payload, _ := json.Marshal(s)
	mac := hmac.New(sha256.New, secret)
	mac.Write(payload)
	sig := mac.Sum(nil)
	return base64.RawURLEncoding.EncodeToString(payload) + "." +
		base64.RawURLEncoding.EncodeToString(sig)
}

func ParseOAuthState(raw string, secret []byte, maxAge time.Duration) (*OAuthState, error) {
	for i := 0; i < len(raw); i++ {
		if raw[i] == '.' {
			payloadB64, sigB64 := raw[:i], raw[i+1:]
			payload, err := base64.RawURLEncoding.DecodeString(payloadB64)
			if err != nil {
				return nil, err
			}
			sig, err := base64.RawURLEncoding.DecodeString(sigB64)
			if err != nil {
				return nil, err
			}
			mac := hmac.New(sha256.New, secret)
			mac.Write(payload)
			if !hmac.Equal(sig, mac.Sum(nil)) {
				return nil, errors.New("bad signature")
			}
			var s OAuthState
			if err := json.Unmarshal(payload, &s); err != nil {
				return nil, err
			}
			if time.Since(time.Unix(s.IssuedAt, 0)) > maxAge {
				return nil, errors.New("state expired")
			}
			return &s, nil
		}
	}
	return nil, errors.New("malformed state")
}
