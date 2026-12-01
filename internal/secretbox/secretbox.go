// Package secretbox provides AES-256-GCM encryption for secrets at rest.
package secretbox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
)

// Box encrypts and decrypts small secrets with AES-256-GCM.
type Box struct {
	aead cipher.AEAD
}

// New creates a Box from a base64/hex/raw key. A non-32-byte input is hashed
// with SHA-256, so any non-empty passphrase is accepted.
func New(key string) (*Box, error) {
	if key == "" {
		return nil, errors.New("secretbox: empty key")
	}
	var raw []byte
	if decoded, err := base64.StdEncoding.DecodeString(key); err == nil && len(decoded) == 32 {
		raw = decoded
	} else if decoded, err := base64.RawStdEncoding.DecodeString(key); err == nil && len(decoded) == 32 {
		raw = decoded
	} else {
		sum := sha256.Sum256([]byte(key))
		raw = sum[:]
	}
	return NewFromKey(raw)
}

// NewFromKey creates a Box from exactly 32 key bytes.
func NewFromKey(key []byte) (*Box, error) {
	if len(key) != 32 {
		return nil, fmt.Errorf("secretbox: key must be 32 bytes, got %d", len(key))
	}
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

// Encrypt returns nonce||ciphertext.
func (b *Box) Encrypt(plaintext []byte) ([]byte, error) {
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	return b.aead.Seal(nonce, nonce, plaintext, nil), nil
}

// Decrypt opens nonce||ciphertext.
func (b *Box) Decrypt(ciphertext []byte) ([]byte, error) {
	ns := b.aead.NonceSize()
	if len(ciphertext) < ns {
		return nil, errors.New("secretbox: ciphertext too short")
	}
	nonce, data := ciphertext[:ns], ciphertext[ns:]
	return b.aead.Open(nil, nonce, data, nil)
}

// EncryptString encrypts a string.
func (b *Box) EncryptString(s string) ([]byte, error) {
	return b.Encrypt([]byte(s))
}

// DecryptString decrypts a string.
func (b *Box) DecryptString(ciphertext []byte) (string, error) {
	plain, err := b.Decrypt(ciphertext)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

// GenerateKey returns a fresh base64-encoded 32-byte key.
func GenerateKey() (string, error) {
	key := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(key), nil
}
