// Package secret encrypts small values (SMTP passwords) at rest with
// AES-256-GCM.
package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// KeySize is the AES-256 key length in bytes.
const KeySize = 32

// KeyFileName is where an auto-generated key is persisted in the data dir.
const KeyFileName = "secret.key"

// Box encrypts and decrypts with one key.
type Box struct {
	aead cipher.AEAD
}

// Source tells where Load found the key.
type Source string

// Key sources.
const (
	SourceEnv       Source = "env"
	SourceFile      Source = "file"
	SourceGenerated Source = "generated"
)

// Load returns a Box using envKey (base64) when non-empty. Otherwise it reads
// <dataDir>/secret.key, creating it with a random key (mode 0600) if missing.
func Load(dataDir, envKey string) (*Box, Source, error) {
	if envKey != "" {
		key, err := decodeKey(envKey)
		if err != nil {
			return nil, "", fmt.Errorf("PIGEONBOX_SECRET_KEY: %w", err)
		}
		b, err := New(key)
		return b, SourceEnv, err
	}

	path := filepath.Join(dataDir, KeyFileName)
	data, err := os.ReadFile(path) //nolint:gosec // path is the configured data dir
	if err == nil {
		key, err := decodeKey(string(data))
		if err != nil {
			return nil, "", fmt.Errorf("%s: %w", path, err)
		}
		b, err := New(key)
		return b, SourceFile, err
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, "", err
	}

	key := make([]byte, KeySize)
	_, _ = rand.Read(key)
	if err := os.MkdirAll(dataDir, 0o750); err != nil {
		return nil, "", err
	}
	// O_EXCL: never overwrite a key created concurrently.
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // path is the configured data dir
	if err != nil {
		return nil, "", fmt.Errorf("create %s: %w", path, err)
	}
	_, werr := f.WriteString(base64.StdEncoding.EncodeToString(key) + "\n")
	if err := errors.Join(werr, f.Close()); err != nil {
		return nil, "", fmt.Errorf("write %s: %w", path, err)
	}
	b, err := New(key)
	return b, SourceGenerated, err
}

func decodeKey(s string) ([]byte, error) {
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(s))
	if err != nil {
		return nil, fmt.Errorf("key is not valid base64: %w", err)
	}
	if len(key) != KeySize {
		return nil, fmt.Errorf("key must be %d bytes, got %d", KeySize, len(key))
	}
	return key, nil
}

// New returns a Box for a 32-byte key.
func New(key []byte) (*Box, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Box{aead: aead}, nil
}

// Encrypt returns nonce || ciphertext.
func (b *Box) Encrypt(plaintext []byte) []byte {
	nonce := make([]byte, b.aead.NonceSize())
	_, _ = rand.Read(nonce)
	return b.aead.Seal(nonce, nonce, plaintext, nil)
}

// Decrypt reverses Encrypt. It fails if the data was tampered with or
// encrypted with another key.
func (b *Box) Decrypt(data []byte) ([]byte, error) {
	n := b.aead.NonceSize()
	if len(data) < n {
		return nil, errors.New("ciphertext too short")
	}
	return b.aead.Open(nil, data[:n], data[n:], nil)
}
