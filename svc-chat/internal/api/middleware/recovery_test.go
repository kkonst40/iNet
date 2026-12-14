package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRecoveryLogsPanicAndAccessLogWith500(t *testing.T) {
	buf := captureDefaultLogger(t)

	handler := CreateStack(Logger, Recovery)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom")
	}))

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/panic", nil))

	require.Equal(t, http.StatusInternalServerError, recorder.Code)

	entries := decodeLogEntries(t, buf)
	require.Len(t, entries, 2)

	var panicEntry, accessEntry map[string]any
	for _, entry := range entries {
		switch entry["msg"] {
		case "panic_recovered":
			panicEntry = entry
		case "http_request":
			accessEntry = entry
		}
	}

	require.NotNil(t, panicEntry, "panic_recovered log is missing")
	require.Equal(t, "ERROR", panicEntry["level"])
	require.Equal(t, "boom", panicEntry["error"])
	require.Contains(t, panicEntry["stack"], "TestRecoveryLogsPanicAndAccessLogWith500")
	require.NotEmpty(t, panicEntry["request_id"])

	require.NotNil(t, accessEntry, "http_request log is missing")
	require.Equal(t, "ERROR", accessEntry["level"])
	require.Equal(t, http.StatusInternalServerError, intField(t, accessEntry, "status"))
	require.Equal(t, "unmatched", accessEntry["route"])
}
