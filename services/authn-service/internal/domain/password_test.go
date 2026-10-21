package domain

import "testing"

func TestHashCheckRoundTrip(t *testing.T) {
	hash, err := HashPassword("S3cret!pass")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	if hash == "S3cret!pass" {
		t.Fatal("hash must not equal plaintext")
	}
	if !CheckPassword(hash, "S3cret!pass") {
		t.Fatal("correct password rejected")
	}
	if CheckPassword(hash, "wrong") {
		t.Fatal("wrong password accepted")
	}
}
