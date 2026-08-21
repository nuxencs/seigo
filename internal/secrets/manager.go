package secrets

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

const keyLength = 32

type Manager struct {
	aead cipher.AEAD
}

func LoadOrCreate(path string) (*Manager, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, errors.New("secret key file path is empty")
	}

	encoded, err := os.ReadFile(path)
	if err == nil {
		return fromEncodedKey(encoded)
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read secret key file: %w", err)
	}

	key := make([]byte, keyLength)
	if _, err := rand.Read(key); err != nil {
		return nil, fmt.Errorf("generate secret key: %w", err)
	}
	if directory := filepath.Dir(path); directory != "." {
		if err := os.MkdirAll(directory, 0o700); err != nil {
			return nil, fmt.Errorf("create secret key directory: %w", err)
		}
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			encoded, readErr := os.ReadFile(path)
			if readErr != nil {
				return nil, fmt.Errorf("read concurrently created secret key: %w", readErr)
			}
			return fromEncodedKey(encoded)
		}
		return nil, fmt.Errorf("create secret key file: %w", err)
	}
	encoded = []byte(base64.RawStdEncoding.EncodeToString(key) + "\n")
	if _, err := file.Write(encoded); err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("write secret key file: %w", err)
	}
	if err := file.Close(); err != nil {
		return nil, fmt.Errorf("close secret key file: %w", err)
	}
	return New(key)
}

func New(key []byte) (*Manager, error) {
	if len(key) != keyLength {
		return nil, fmt.Errorf("secret key must contain %d bytes", keyLength)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("create secret cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("create secret seal: %w", err)
	}
	return &Manager{aead: aead}, nil
}

func (manager *Manager) Seal(plaintext string, purpose string) ([]byte, error) {
	if plaintext == "" {
		return nil, nil
	}
	nonce := make([]byte, manager.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("generate secret nonce: %w", err)
	}
	sealed := manager.aead.Seal(nil, nonce, []byte(plaintext), []byte(purpose))
	return append(nonce, sealed...), nil
}

func (manager *Manager) Open(sealed []byte, purpose string) (string, error) {
	if len(sealed) == 0 {
		return "", nil
	}
	nonceSize := manager.aead.NonceSize()
	if len(sealed) <= nonceSize {
		return "", errors.New("encrypted secret is truncated")
	}
	plaintext, err := manager.aead.Open(nil, sealed[:nonceSize], sealed[nonceSize:], []byte(purpose))
	if err != nil {
		return "", errors.New("encrypted secret could not be opened")
	}
	return string(plaintext), nil
}

func fromEncodedKey(encoded []byte) (*Manager, error) {
	key, err := base64.RawStdEncoding.DecodeString(strings.TrimSpace(string(encoded)))
	if err != nil {
		return nil, fmt.Errorf("decode secret key file: %w", err)
	}
	return New(key)
}
