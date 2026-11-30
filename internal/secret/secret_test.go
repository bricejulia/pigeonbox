package secret

import (
	"bytes"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRoundTripAndTamper(t *testing.T) {
	b, err := New(bytes.Repeat([]byte{7}, KeySize))
	if err != nil {
		t.Fatal(err)
	}
	ct := b.Encrypt([]byte("s3cr3t"))
	if bytes.Contains(ct, []byte("s3cr3t")) {
		t.Fatal("plaintext visible in ciphertext")
	}
	if ct2 := b.Encrypt([]byte("s3cr3t")); bytes.Equal(ct, ct2) {
		t.Fatal("nonce reuse: identical ciphertexts")
	}
	pt, err := b.Decrypt(ct)
	if err != nil || string(pt) != "s3cr3t" {
		t.Fatalf("decrypt: %q %v", pt, err)
	}
	ct[len(ct)-1] ^= 1
	if _, err := b.Decrypt(ct); err == nil {
		t.Fatal("tampered ciphertext accepted")
	}
	if _, err := b.Decrypt([]byte{1}); err == nil {
		t.Fatal("short ciphertext accepted")
	}
}

func TestLoadGeneratesAndReusesKey(t *testing.T) {
	dir := t.TempDir()
	b1, src, err := Load(dir, "")
	if err != nil || src != SourceGenerated {
		t.Fatalf("first load: %v %v", src, err)
	}
	info, err := os.Stat(filepath.Join(dir, KeyFileName))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("key file mode %v, want 0600", info.Mode().Perm())
	}

	b2, src, err := Load(dir, "")
	if err != nil || src != SourceFile {
		t.Fatalf("second load: %v %v", src, err)
	}
	if pt, err := b2.Decrypt(b1.Encrypt([]byte("x"))); err != nil || string(pt) != "x" {
		t.Fatal("reloaded key differs from generated key")
	}
}

func TestLoadFromEnv(t *testing.T) {
	key := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{1}, KeySize))
	dir := t.TempDir()
	if _, src, err := Load(dir, key); err != nil || src != SourceEnv {
		t.Fatalf("env load: %v %v", src, err)
	}
	if _, err := os.Stat(filepath.Join(dir, KeyFileName)); !os.IsNotExist(err) {
		t.Fatal("env key must not write a key file")
	}
	for _, bad := range []string{"not base64!", base64.StdEncoding.EncodeToString([]byte("short"))} {
		if _, _, err := Load(dir, bad); err == nil || !strings.Contains(err.Error(), "PIGEONBOX_SECRET_KEY") {
			t.Errorf("bad key %q: %v", bad, err)
		}
	}
}
