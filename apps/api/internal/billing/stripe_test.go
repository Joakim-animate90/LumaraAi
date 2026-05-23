package billing

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"testing"
	"time"
)

func sign(secret string, t int64, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strconv.FormatInt(t, 10)))
	mac.Write([]byte{'.'})
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

func TestVerifyStripeSig_Valid(t *testing.T) {
	body := []byte(`{"id":"evt_1","type":"customer.subscription.created"}`)
	now := time.Now().Unix()
	sig := sign("whsec_test", now, body)
	header := "t=" + strconv.FormatInt(now, 10) + ",v1=" + sig
	if err := verifyStripeSig(header, body, "whsec_test"); err != nil {
		t.Fatalf("expected valid: %v", err)
	}
}

func TestVerifyStripeSig_Bad(t *testing.T) {
	body := []byte(`{"id":"evt_1"}`)
	now := time.Now().Unix()
	header := "t=" + strconv.FormatInt(now, 10) + ",v1=deadbeef"
	if err := verifyStripeSig(header, body, "whsec_test"); err == nil {
		t.Fatal("expected bad signature")
	}
}

func TestVerifyStripeSig_Stale(t *testing.T) {
	body := []byte(`{}`)
	old := time.Now().Add(-10 * time.Minute).Unix()
	sig := sign("whsec_test", old, body)
	header := "t=" + strconv.FormatInt(old, 10) + ",v1=" + sig
	if err := verifyStripeSig(header, body, "whsec_test"); err == nil {
		t.Fatal("expected stale rejection")
	}
}

func TestVerifyStripeSig_Empty(t *testing.T) {
	if err := verifyStripeSig("", nil, ""); err == nil {
		t.Fatal("expected error for empty inputs")
	}
}
