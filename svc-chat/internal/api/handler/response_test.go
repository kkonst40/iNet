package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	errs "github.com/kkonst40/svc-chat/internal/domain/errors"
	"github.com/kkonst40/svc-chat/internal/observability/logger"
)

func TestWriteErrorFallbackLogsSanitizedError(t *testing.T) {
	var buf bytes.Buffer
	log, err := logger.New("prod", "", &buf)
	require.NoError(t, err)

	previous := slog.Default()
	slog.SetDefault(log)
	t.Cleanup(func() {
		slog.SetDefault(previous)
	})

	recorder := httptest.NewRecorder()
	WriteError(
		context.Background(),
		recorder,
		fmt.Errorf("%w: login=alice chat_name=secret-chat text=private-message", errs.ErrInternal),
	)

	require.Equal(t, http.StatusInternalServerError, recorder.Code)

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	require.Len(t, lines, 1)

	var entry map[string]any
	require.NoError(t, json.Unmarshal([]byte(lines[0]), &entry))
	require.Equal(t, "http_error", entry["msg"])

	errorText, ok := entry["error"].(string)
	require.True(t, ok, "error is missing")
	require.Contains(t, errorText, "internal error")
	require.Contains(t, errorText, "[REDACTED]")

	errorType, ok := entry["error_type"].(string)
	require.True(t, ok, "error_type is missing")
	require.NotEmpty(t, errorType)

	output := buf.String()
	for _, pii := range []string{"alice", "secret-chat", "private-message", "login="} {
		require.NotContains(t, output, pii)
	}
}
