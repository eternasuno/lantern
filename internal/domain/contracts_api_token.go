package domain

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	MaxAPITokens             = 20
	maxAPITokenNameRunes     = 64
	apiTokenPrefix           = "lt_"
	apiTokenSecretRandomSize = 32
)

// APIToken is the stored, non-secret part of an external API token. The secret
// itself is shown once on creation and only its SHA-256 hash is persisted.
type APIToken struct {
	ID        string
	Name      string
	CreatedAt time.Time
}

type APITokenRepository interface {
	// List returns every token in creation order (id ASC).
	List(ctx context.Context) ([]APIToken, error)
	// Create inserts the token with its secret hash; it fails with
	// ErrAPITokenLimitExceeded when MaxAPITokens tokens already exist.
	Create(ctx context.Context, token APIToken, hash []byte) (APIToken, error)
	// Delete removes the token; an unknown id succeeds with no change.
	Delete(ctx context.Context, id string) error
	// ExistsByHash reports whether a token with this secret hash exists.
	ExistsByHash(ctx context.Context, hash []byte) (bool, error)
}

// ValidateAPITokenName trims the name and requires 1..maxAPITokenNameRunes
// runes of valid UTF-8.
func ValidateAPITokenName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > maxAPITokenNameRunes {
		return "", NewError(ErrInvalidAPITokenName, nil)
	}

	return name, nil
}

// NewAPITokenSecret returns a fresh `lt_<base64url>` secret and its hash.
func NewAPITokenSecret() (string, []byte) {
	raw := make([]byte, apiTokenSecretRandomSize)
	_, _ = rand.Read(raw)

	secret := apiTokenPrefix + base64.RawURLEncoding.EncodeToString(raw)

	return secret, HashAPITokenSecret(secret)
}

// HashAPITokenSecret is the lookup key stored for a token secret.
func HashAPITokenSecret(secret string) []byte {
	sum := sha256.Sum256([]byte(secret))

	return sum[:]
}
