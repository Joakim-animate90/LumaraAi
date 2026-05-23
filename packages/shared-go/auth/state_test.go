package auth

import (
	"testing"
	"time"
)

func TestOAuthStateRoundtrip(t *testing.T) {
	secret := []byte("test-secret-test-secret-test-secret")
	s := NewOAuthState("google", "/dashboard", "")
	signed := s.Sign(secret)
	got, err := ParseOAuthState(signed, secret, time.Minute)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got.Provider != "google" || got.ReturnTo != "/dashboard" {
		t.Fatalf("roundtrip mismatch: %+v", got)
	}
}

func TestOAuthStateTampered(t *testing.T) {
	secret := []byte("test-secret-test-secret-test-secret")
	s := NewOAuthState("google", "/dashboard", "")
	signed := s.Sign(secret) + "x"
	if _, err := ParseOAuthState(signed, secret, time.Minute); err == nil {
		t.Fatal("expected error for tampered state")
	}
}

func TestOAuthStateWrongSecret(t *testing.T) {
	s := NewOAuthState("google", "/dashboard", "")
	signed := s.Sign([]byte("secret-a-secret-a-secret-a-secret-a"))
	if _, err := ParseOAuthState(signed, []byte("secret-b-secret-b-secret-b-secret-b"), time.Minute); err == nil {
		t.Fatal("expected error with wrong secret")
	}
}

func TestOAuthStateExpired(t *testing.T) {
	secret := []byte("test-secret-test-secret-test-secret")
	s := NewOAuthState("google", "/dashboard", "")
	s.IssuedAt = time.Now().Add(-2 * time.Hour).Unix()
	signed := s.Sign(secret)
	if _, err := ParseOAuthState(signed, secret, time.Minute); err == nil {
		t.Fatal("expected expiry error")
	}
}
