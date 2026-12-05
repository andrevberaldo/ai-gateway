package auth

import "testing"

func TestAPIKeyRoundTrip(t *testing.T) {
	key, prefix, hash := NewAPIKey()
	p, ok := ParseAPIKey(key)
	if !ok || p != prefix {
		t.Fatalf("ParseAPIKey(%q) = %q, %v", key, p, ok)
	}
	if !EqualHash(hash, HashToken(key)) {
		t.Error("hash não confere")
	}
	for _, bad := range []string{"", "agw_x", "abc_def_ghi", "agw__x", "agw_x_"} {
		if _, ok := ParseAPIKey(bad); ok {
			t.Errorf("%q deveria ser inválida", bad)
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
		t.Error("texto adulterado deveria falhar")
	}
	if _, err := NewSealer([32]byte{8}).Open(s.Seal("x")); err == nil {
		t.Error("chave errada deveria falhar")
	}
}

func TestPassword(t *testing.T) {
	if _, err := HashPassword("curta"); err == nil {
		t.Error("senha curta deveria falhar")
	}
	h, err := HashPassword("senha-longa-123")
	if err != nil || !CheckPassword(h, "senha-longa-123") || CheckPassword(h, "outra") {
		t.Error("bcrypt não confere")
	}
}
