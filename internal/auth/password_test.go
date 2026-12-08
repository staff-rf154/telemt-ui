package auth

import (
	"strings"
	"testing"
)

func TestHashAndVerify(t *testing.T) {
	hash, err := HashPassword("correct-horse-battery")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	if !strings.HasPrefix(hash, "$argon2id$") {
		t.Fatalf("unexpected hash format: %q", hash)
	}
	ok, err := VerifyPassword(hash, "correct-horse-battery")
	if err != nil || !ok {
		t.Fatalf("verify correct: ok=%v err=%v", ok, err)
	}
	ok, err = VerifyPassword(hash, "wrong-password-123")
	if err != nil || ok {
		t.Fatalf("verify wrong: ok=%v err=%v", ok, err)
	}
}

func TestShortPasswordRejected(t *testing.T) {
	if _, err := HashPassword("abcd"); err == nil {
		t.Fatal("expected error for short password")
	}
	if _, err := HashPassword("abcde"); err != nil {
		t.Fatalf("expected 5-character password to be accepted: %v", err)
	}
}

func TestMalformedHash(t *testing.T) {
	for _, encoded := range []string{"", "plain", "$argon2id$v=19$bad$salt$key"} {
		if _, err := VerifyPassword(encoded, "whatever-password"); err == nil {
			t.Fatalf("expected error for %q", encoded)
		}
	}
}
