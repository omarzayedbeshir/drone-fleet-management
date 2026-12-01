package credentials

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strings"
)

const (
	KeyEnv              = "AEROSYNC_CREDENTIALS_KEY"
	RequireEncryptedEnv = "AEROSYNC_REQUIRE_ENCRYPTED_CREDENTIALS"
	sealedPrefix        = "enc:v1:"
	keySize             = 32
)

var (
	ErrInvalidKey    = errors.New("invalid credentials key")
	ErrUndecryptable = errors.New("credentials cannot be decrypted")
)

type Key struct {
	aead cipher.AEAD
}

func NewKey() (string, error) {
	raw := make([]byte, keySize)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(raw), nil
}

func ParseKey(encoded string) (Key, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil || len(raw) != keySize {
		return Key{}, fmt.Errorf("%w: expected %d bytes encoded as base64", ErrInvalidKey, keySize)
	}
	block, err := aes.NewCipher(raw)
	if err != nil {
		return Key{}, ErrInvalidKey
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return Key{}, ErrInvalidKey
	}
	return Key{aead: aead}, nil
}

func IsSealed(value string) bool { return strings.HasPrefix(value, sealedPrefix) }

func binding(ref, name string) []byte {
	return []byte("aerosync-credential:v1:" + strings.ToLower(ref) + ":" + strings.ToLower(name))
}

func (k Key) Seal(ref, name, plaintext string) (string, error) {
	if k.aead == nil {
		return "", ErrInvalidKey
	}
	if ref == "" || name == "" || plaintext == "" {
		return "", errors.New("reference, name and secret are required")
	}
	nonce := make([]byte, k.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := k.aead.Seal(nonce, nonce, []byte(plaintext), binding(ref, name))
	return sealedPrefix + base64.RawURLEncoding.EncodeToString(sealed), nil
}

func (k Key) Open(ref, name, value string) (string, error) {
	if k.aead == nil {
		return "", ErrInvalidKey
	}
	if !IsSealed(value) {
		return "", fmt.Errorf("%w: value is not encrypted", ErrUndecryptable)
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(strings.TrimPrefix(value, sealedPrefix))
	if err != nil || len(raw) <= k.aead.NonceSize() {
		return "", fmt.Errorf("%w: malformed value", ErrUndecryptable)
	}
	nonce, body := raw[:k.aead.NonceSize()], raw[k.aead.NonceSize():]
	plain, err := k.aead.Open(nil, nonce, body, binding(ref, name))
	if err != nil {
		return "", fmt.Errorf("%w: wrong key or modified value", ErrUndecryptable)
	}
	return string(plain), nil
}

type DecryptingProvider struct {
	Inner            Provider
	Key              *Key
	RequireEncrypted bool
}

func reservedRef(ref string) bool {
	return strings.EqualFold(ref, "credentials") || strings.EqualFold(ref, "require")
}

func (p DecryptingProvider) Get(ctx context.Context, ref string) (Credentials, error) {
	if reservedRef(ref) {
		return Credentials{}, fmt.Errorf("%w: %q is reserved", ErrNotFound, ref)
	}
	if p.Inner == nil {
		return Credentials{}, fmt.Errorf("%w: no provider configured", ErrNotFound)
	}
	stored, err := p.Inner.Get(ctx, ref)
	if err != nil {
		return Credentials{}, err
	}
	out := make(map[string]string, len(stored.values))
	for name, value := range stored.values {
		switch {
		case IsSealed(value):
			if p.Key == nil {
				return Credentials{}, fmt.Errorf("%w: %s for %q is encrypted but %s is not set", ErrUndecryptable, name, ref, KeyEnv)
			}
			plain, err := p.Key.Open(ref, name, value)
			if err != nil {
				return Credentials{}, fmt.Errorf("%w (%s for %q)", err, name, ref)
			}
			out[name] = plain
		case p.RequireEncrypted:
			return Credentials{}, fmt.Errorf("%w: %s for %q is stored as plain text", ErrUndecryptable, name, ref)
		default:
			out[name] = value
		}
	}
	return New(out), nil
}

func FromEnvironment() (Provider, error) {
	return fromLookup(os.Getenv, EnvProvider{})
}

func fromLookup(getenv func(string) string, inner Provider) (Provider, error) {
	p := DecryptingProvider{Inner: inner, RequireEncrypted: strings.EqualFold(strings.TrimSpace(getenv(RequireEncryptedEnv)), "true")}
	if encoded := getenv(KeyEnv); encoded != "" {
		key, err := ParseKey(encoded)
		if err != nil {
			return nil, err
		}
		p.Key = &key
	}
	if p.RequireEncrypted && p.Key == nil {
		return nil, fmt.Errorf("%w: %s is required when %s=true", ErrInvalidKey, KeyEnv, RequireEncryptedEnv)
	}
	return p, nil
}
