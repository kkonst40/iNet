package middleware

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	"github.com/stretchr/testify/require"

	apihandler "github.com/kkonst40/svc-sso/internal/api/handler"
	"github.com/kkonst40/svc-sso/internal/api/requestinfo"
	"github.com/kkonst40/svc-sso/internal/observability/logger"
)

func captureDefaultLogger(t *testing.T) *bytes.Buffer {
	t.Helper()

	var buf bytes.Buffer
	log, err := logger.New("prod", "", &buf)
	require.NoError(t, err)

	previous := slog.Default()
	slog.SetDefault(log)
	t.Cleanup(func() {
		slog.SetDefault(previous)
	})

	return &buf
}

func decodeLogEntries(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	entries := make([]map[string]any, 0, len(lines))
	for _, line := range lines {
		if line == "" {
			continue
		}

		var entry map[string]any
		require.NoError(t, json.Unmarshal([]byte(line), &entry), "log line is not valid JSON: %q", line)
		entries = append(entries, entry)
	}

	return entries
}

func TestLoggerAccessLogIncludesRequestContextAndErrorKind(t *testing.T) {
	buf := captureDefaultLogger(t)

	userID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000601")
	requestID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000602")

	handler := Logger(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		info := requestinfo.FromContext(r.Context())
		require.NotNil(t, info)
		info.SetUserID(userID)

		apihandler.WriteError(
			r.Context(),
			w,
			http.StatusBadRequest,
			"Invalid request body",
			"invalid_request",
			errors.New("bad body"),
		)
	}))

	request := httptest.NewRequest(http.MethodPost, "/login?secret=query", nil)
	request.Header.Set("X-Request-ID", requestID.String())
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusBadRequest, recorder.Code)
	require.Equal(t, requestID.String(), recorder.Header().Get("X-Request-ID"))

	entries := decodeLogEntries(t, buf)
	require.Len(t, entries, 1)

	entry := entries[0]
	require.Equal(t, "http_request", entry["msg"])
	require.Equal(t, "INFO", entry["level"])
	require.Equal(t, "POST", entry["method"])
	require.Equal(t, "unmatched", entry["route"])
	require.Equal(t, float64(http.StatusBadRequest), entry["status"])
	require.Equal(t, requestID.String(), entry["request_id"])
	require.Equal(t, userID.String(), entry["user_id"])
	require.Equal(t, "invalid_request", entry["error_kind"])
	require.Nil(t, entry["error"])
	require.NotContains(t, buf.String(), "secret=query")
}

func TestLoggerRecordsServerErrorsAtErrorLevel(t *testing.T) {
	buf := captureDefaultLogger(t)

	handler := Logger(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		apihandler.WriteError(
			r.Context(),
			w,
			http.StatusInternalServerError,
			"Internal server error",
			"internal",
			errors.New("database is down"),
		)
	}))

	request := httptest.NewRequest(http.MethodGet, "/me", nil)
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusInternalServerError, recorder.Code)

	entries := decodeLogEntries(t, buf)
	require.Len(t, entries, 1)

	entry := entries[0]
	require.Equal(t, "ERROR", entry["level"])
	require.Equal(t, "internal", entry["error_kind"])
	require.Contains(t, entry["error"], "database is down")
	require.NotEmpty(t, entry["error_type"])
}

func TestRecoveryLogsPanicWithStack(t *testing.T) {
	buf := captureDefaultLogger(t)

	handler := Recovery(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom")
	}))

	request := httptest.NewRequest(http.MethodGet, "/panic", nil)
	recorder := httptest.NewRecorder()

	require.NotPanics(t, func() {
		handler.ServeHTTP(recorder, request)
	})
	require.Equal(t, http.StatusInternalServerError, recorder.Code)

	entries := decodeLogEntries(t, buf)
	require.Len(t, entries, 1)

	entry := entries[0]
	require.Equal(t, "panic_recovered", entry["msg"])
	require.Equal(t, "ERROR", entry["level"])
	require.Equal(t, "boom", entry["error"])
	require.NotEmpty(t, entry["stack"])
}
