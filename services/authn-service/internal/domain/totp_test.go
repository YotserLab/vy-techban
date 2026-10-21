package domain

import (
	"testing"
	"time"
)

// RFC 6238 Appendix B test secret: ASCII "12345678901234567890" in base32.
const rfc6238Secret = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"

func TestTOTPCodeRFC6238Vectors(t *testing.T) {
	// RFC 6238 8-digit vectors truncated to our 6-digit window.
	cases := []struct {
		unix int64
		want string
	}{
		{59, "287082"},
		{1111111109, "081804"},
		{1111111111, "050471"},
		{1234567890, "005924"},
		{2000000000, "279037"},
	}
	for _, c := range cases {
		got, err := TOTPCode(rfc6238Secret, time.Unix(c.unix, 0).UTC())
		if err != nil {
			t.Fatalf("TOTPCode(%d): %v", c.unix, err)
		}
		if got != c.want {
			t.Errorf("TOTPCode(%d) = %s, want %s", c.unix, got, c.want)
		}
	}
}

func TestTOTPCodeRejectsBadSecret(t *testing.T) {
	if _, err := TOTPCode("not!base32", time.Now()); err == nil {
		t.Fatal("expected error for invalid secret")
	}
}

func TestVerifyTOTPAcceptsCurrentCode(t *testing.T) {
	secret, err := GenerateMFASecret()
	if err != nil {
		t.Fatalf("GenerateMFASecret: %v", err)
	}
	code, err := TOTPCode(secret, time.Now().UTC())
	if err != nil {
		t.Fatalf("TOTPCode: %v", err)
	}
	if !VerifyTOTP(secret, code) {
		t.Fatal("current-window code rejected")
	}
	if VerifyTOTP(secret, "000000") && code != "000000" {
		t.Fatal("arbitrary code accepted")
	}
	if VerifyTOTP("garbage", code) {
		t.Fatal("invalid secret accepted")
	}
}
