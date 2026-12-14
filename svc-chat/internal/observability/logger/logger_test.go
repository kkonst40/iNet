package logger

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"uuid"

	"github.com/stretchr/testify/require"
)

func decodeLogLines(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	result := make([]map[string]any, 0, len(lines))
	for _, line := range lines {
		if line == "" {
			continue
		}

		var entry map[string]any
		require.NoError(t, json.Unmarshal([]byte(line), &entry), "log line is not valid JSON: %q", line)
		result = append(result, entry)
	}

	return result
}

func TestNewProductionWritesJSONWithBaseAttributes(t *testing.T) {
	var buf bytes.Buffer

	log, err := New("prod", "", &buf)
	require.NoError(t, err)
	log.Info("hello", "answer", 42)

	entries := decodeLogLines(t, &buf)
	require.Len(t, entries, 1)

	entry := entries[0]
	require.Equal(t, serviceName, entry["service"])
	require.Equal(t, "prod", entry["env"])

	version, ok := entry["version"].(string)
	require.True(t, ok)
	require.NotEmpty(t, version)

	_, ok = entry["instance"].(string)
	require.True(t, ok, "instance is missing")
}

func TestNewRejectsUnknownEnvironment(t *testing.T) {
	var buf bytes.Buffer

	_, err := New("staging", "", &buf)
	require.Error(t, err)
}

func TestNewRejectsUnknownLevel(t *testing.T) {
	var buf bytes.Buffer

	_, err := New("prod", "verbose", &buf)
	require.Error(t, err)
}

func TestNewRejectsNilWriter(t *testing.T) {
	_, err := New("prod", "", nil)
	require.Error(t, err)
}

func TestNewDevWritesText(t *testing.T) {
	var buf bytes.Buffer

	log, err := New("dev", "", &buf)
	require.NoError(t, err)
	log.Info("hello", "answer", 42)

	output := buf.String()
	require.Contains(t, output, "service=svc-chat")
	require.False(t, strings.HasPrefix(strings.TrimSpace(output), "{"))
}

func TestLevelOverride(t *testing.T) {
	t.Run("debug enabled in prod", func(t *testing.T) {
		var buf bytes.Buffer

		log, err := New("prod", "debug", &buf)
		require.NoError(t, err)
		log.Debug("visible")

		require.Contains(t, buf.String(), "visible")
	})

	t.Run("info suppressed in dev", func(t *testing.T) {
		var buf bytes.Buffer

		log, err := New("dev", "error", &buf)
		require.NoError(t, err)
		log.Info("hidden")

		require.NotContains(t, buf.String(), "hidden")
	})
}

func TestContextHandlerPreservesRequestIDWithAttrsAndGroup(t *testing.T) {
	var buf bytes.Buffer

	log, err := New("prod", "", &buf)
	require.NoError(t, err)

	requestID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000500")
	ctx := ContextWithRequestID(context.Background(), requestID)

	log.With("component", "test").WithGroup("details").InfoContext(ctx, "hello")

	output := buf.String()
	require.Contains(t, output, `"request_id"`)
	require.Contains(t, output, requestID.String())
	require.Contains(t, output, `"component":"test"`)
}

func TestContextHandlerToleratesNilContext(t *testing.T) {
	var buf bytes.Buffer

	log, err := New("prod", "", &buf)
	require.NoError(t, err)

	require.NotPanics(t, func() {
		//nolint:staticcheck // explicit nil is the case under test
		log.InfoContext(nil, "no request id")
	})
}

func TestRedaction(t *testing.T) {
	var buf bytes.Buffer

	log, err := New("prod", "", &buf)
	require.NoError(t, err)

	log.Info(
		"redaction",
		"password", "secret-password",
		"token", "secret-token",
		"cookie", "session=1",
		"authorization", "Bearer token",
		"text", "private message",
		"chat_name", "private chat",
		"login", "alice",
		"email", "alice@example.com",
		"payload", `{"login":"alice"}`,
		"user_id", "keep-me",
	)

	entries := decodeLogLines(t, &buf)
	require.Len(t, entries, 1)

	entry := entries[0]
	for _, key := range []string{
		"password", "token", "cookie", "authorization", "text", "chat_name",
		"login", "email", "payload",
	} {
		require.Equal(t, "[REDACTED]", entry[key], "key %q", key)
	}
	require.Equal(t, "keep-me", entry["user_id"])
}

func TestRedactionInsideGroup(t *testing.T) {
	var buf bytes.Buffer

	log, err := New("prod", "", &buf)
	require.NoError(t, err)

	log.WithGroup("data").Info("group", "text", "private message", "user_id", "keep-me")

	output := buf.String()
	require.NotContains(t, output, "private message")
	require.Contains(t, output, "keep-me")
}

func TestSecretLogValuer(t *testing.T) {
	var buf bytes.Buffer

	log, err := New("prod", "", &buf)
	require.NoError(t, err)

	log.Info("credentials", "value", Secret("hunter2"))

	output := buf.String()
	require.NotContains(t, output, "hunter2")
	require.Contains(t, output, "[REDACTED]")
}

func TestErrorTextIsSanitized(t *testing.T) {
	var buf bytes.Buffer

	log, err := New("prod", "", &buf)
	require.NoError(t, err)

	log.Error(
		"failed",
		"error",
		fmt.Errorf("login=alice chat_name=secret-chat text='private message'"),
	)

	output := buf.String()
	for _, pii := range []string{"alice", "secret-chat", "private message"} {
		require.NotContains(t, output, pii)
	}
	require.Contains(t, output, "[REDACTED]")
}

func TestSanitizePostgresDetail(t *testing.T) {
	got := sanitize(`duplicate key value violates unique constraint "users_login_key": Key (login)=(alice) already exists`)

	require.NotContains(t, got, "alice")
	require.Contains(t, got, "[REDACTED]")
}
