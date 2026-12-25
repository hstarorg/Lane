package crypto

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestEncryptAndDecryptSecrets(t *testing.T) {
	key, err := LoadOrCreateSecretKey("test-master-passphrase", "")
	if err != nil || len(key) != 32 {
		t.Fatalf("LoadOrCreateSecretKey env: len=%d err=%v", len(key), err)
	}

	empty, err := EncryptSecrets(key, map[string]string{})
	if err != nil || empty != "" {
		t.Fatalf("expected empty ciphertext for empty map, got %q err=%v", empty, err)
	}
	decEmpty, err := DecryptSecrets(key, "")
	if err != nil || len(decEmpty) != 0 {
		t.Fatalf("expected empty map for empty ciphertext, got %+v err=%v", decEmpty, err)
	}

	in := map[string]string{
		"DATABASE_URL": "postgres://user:pass@host/db",
		"API_KEY":      "sk-secret-123",
	}
	enc, err := EncryptSecrets(key, in)
	if err != nil {
		t.Fatalf("EncryptSecrets: %v", err)
	}
	out, err := DecryptSecrets(key, enc)
	if err != nil {
		t.Fatalf("DecryptSecrets: %v", err)
	}
	if out["DATABASE_URL"] != in["DATABASE_URL"] || out["API_KEY"] != in["API_KEY"] {
		t.Fatalf("round-trip mismatch: got %+v want %+v", out, in)
	}

	wrongKey, _ := LoadOrCreateSecretKey("other-passphrase", "")
	if _, err := DecryptSecrets(wrongKey, enc); !errors.Is(err, ErrInvalidCiphertext) {
		t.Fatalf("expected ErrInvalidCiphertext with wrong key, got %v", err)
	}

	keyFile := filepath.Join(t.TempDir(), "data", ".lane.key")
	k1, err := LoadOrCreateSecretKey("", keyFile)
	if err != nil || len(k1) != 32 {
		t.Fatalf("create key file: len=%d err=%v", len(k1), err)
	}
	k2, err := LoadOrCreateSecretKey("", keyFile)
	if err != nil || string(k1) != string(k2) {
		t.Fatalf("reloading key file mismatch: err=%v", err)
	}
}
