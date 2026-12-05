package auth

import "testing"

func TestAPIKeyRoundTrip(t *testing.T) {
	key, prefix, hash := NewAPIKey()
	p, ok := ParseAPIKey(key)
	if !ok || p != prefix {
		t.Fatalf("ParseAPIKey(%q) = %q, %v", key, p, ok)
	}
	if !EqualHash(hash, HashToken(key)) {
		t.Error("hash mismatch")
	}
	for _, bad := range []string{"", "agw_x", "abc_def_ghi", "agw__x", "agw_x_"} {
		if _, ok := ParseAPIKey(bad); ok {
			t.Errorf("%q should be invalid", bad)
		}
	}
}

func TestSealer(t *testing.T) {
	s := NewSealer([32]byte{7})
	sealed := s.Seal("segredo")
	got, err := s.Open(sealed)
	if err != nil || got != "segredo" {
		t.Fatalf("Open = %q, %v", got, err)
	}
	sealed[len(sealed)-1] ^= 1
	if _, err := s.Open(sealed); err == nil {
		t.Error("tampered ciphertext should fail")
	}
	if _, err := NewSealer([32]byte{8}).Open(s.Seal("x")); err == nil {
		t.Error("wrong key should fail")
	}
}

func TestPassword(t *testing.T) {
	if _, err := HashPassword("curta"); err == nil {
		t.Error("short password should fail")
	}
	h, err := HashPassword("long-password-123")
	if err != nil || !CheckPassword(h, "long-password-123") || CheckPassword(h, "other") {
		t.Error("bcrypt mismatch")
	}
}
