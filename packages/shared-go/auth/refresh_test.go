package auth

import "testing"

func TestRefreshHashRoundtrip(t *testing.T) {
	pepper := []byte("pepper")
	tok, err := GenerateRefreshToken()
	if err != nil {
		t.Fatal(err)
	}
	if len(tok) < 32 {
		t.Fatalf("token too short: %d", len(tok))
	}
	hash := HashRefreshToken(tok, pepper)
	if err := VerifyRefreshToken(tok, hash, pepper); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if err := VerifyRefreshToken(tok+"x", hash, pepper); err == nil {
		t.Fatal("expected mismatch")
	}
	if err := VerifyRefreshToken(tok, hash, []byte("wrong")); err == nil {
		t.Fatal("expected pepper mismatch")
	}
}
