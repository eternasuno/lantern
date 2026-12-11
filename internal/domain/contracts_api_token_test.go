package domain

import (
	"bytes"
	"crypto/sha256"
	"regexp"
	"strings"
	"testing"
)

func TestValidateAPITokenName(t *testing.T) {
	t.Parallel()

	cjkName := strings.Repeat("订", 64)
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{name: "trims whitespace", raw: " \tShortcuts\n", want: "Shortcuts"},
		{name: "empty", raw: ""},
		{name: "whitespace only", raw: " \t\n"},
		{name: "64 CJK runes", raw: cjkName, want: cjkName},
		{name: "65 CJK runes", raw: cjkName + "订"},
		{name: "invalid UTF-8", raw: "token\xff"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := ValidateAPITokenName(tc.raw)
			if tc.want == "" {
				requireDomainError(t, err, ErrInvalidAPITokenName)
			} else if err != nil {
				t.Fatalf("validate token name: %v", err)
			}

			if got != tc.want {
				t.Fatalf("validated name = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestNewAPITokenSecret(t *testing.T) {
	t.Parallel()

	secret, hash := NewAPITokenSecret()
	if !regexp.MustCompile(`^lt_[A-Za-z0-9_-]{43}$`).MatchString(secret) {
		t.Fatal("secret must be lt_ followed by 43 unpadded base64url characters")
	}

	if len(hash) != 32 {
		t.Fatalf("hash length = %d, want 32", len(hash))
	}

	if sum := sha256.Sum256([]byte(secret)); !bytes.Equal(hash, sum[:]) {
		t.Fatal("returned hash is not the SHA-256 of the secret")
	}

	otherSecret, _ := NewAPITokenSecret()
	if otherSecret == secret {
		t.Fatal("generated the same secret twice")
	}
}
