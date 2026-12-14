package app

import (
	"errors"
	"fmt"
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSanitizeConnectionError(t *testing.T) {
	err := errors.New("connection failed for postgres://user:super-secret@db:5432/chat")
	sanitized := sanitizeConnectionError(err, "super-secret")

	require.NotContains(t, sanitized.Error(), "super-secret")
	require.Contains(t, sanitized.Error(), "[REDACTED]")
	require.Contains(t, sanitized.Error(), "postgres://user:")
}

func TestSanitizeConnectionErrorEncodedVariants(t *testing.T) {
	secret := "p@ss/word:100%"
	err := fmt.Errorf(
		"raw=%s query=%s path=%s",
		secret,
		url.QueryEscape(secret),
		url.PathEscape(secret),
	)

	sanitized := sanitizeConnectionError(err, secret)
	for _, leak := range []string{
		secret,
		url.QueryEscape(secret),
		url.PathEscape(secret),
	} {
		require.NotContains(t, sanitized.Error(), leak)
	}
	require.Contains(t, sanitized.Error(), "[REDACTED]")
	require.Contains(t, sanitized.Error(), "raw=")
}

func TestSanitizeConnectionErrorNil(t *testing.T) {
	require.NoError(t, sanitizeConnectionError(nil, "secret"))
}
