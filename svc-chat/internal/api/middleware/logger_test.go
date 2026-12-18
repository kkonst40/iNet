package middleware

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
	"time"
	"uuid"

	"github.com/golang-jwt/jwt/v5"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"

	apihandler "github.com/kkonst40/svc-chat/internal/api/handler"
	"github.com/kkonst40/svc-chat/internal/api/limit/ratelimiter"
	"github.com/kkonst40/svc-chat/internal/api/requestinfo"
	"github.com/kkonst40/svc-chat/internal/config"
	errs "github.com/kkonst40/svc-chat/internal/domain/errors"
	"github.com/kkonst40/svc-chat/internal/observability/logger"
	"github.com/kkonst40/svc-chat/internal/service/auth"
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

func accessLogEntries(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()

	result := make([]map[string]any, 0)
	for _, entry := range decodeLogEntries(t, buf) {
		if entry["msg"] == "http_request" {
			result = append(result, entry)
		}
	}

	return result
}

func intField(t *testing.T, entry map[string]any, key string) int {
	t.Helper()

	value, ok := entry[key].(float64)
	require.True(t, ok, "%s = %v, want a number", key, entry[key])

	return int(value)
}

func TestLoggerAccessLogLevelsAndFields(t *testing.T) {
	userID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000501")

	tests := []struct {
		name      string
		write     func(context.Context, http.ResponseWriter)
		wantLevel string
		wantKind  string
		wantBytes int
	}{
		{
			name: "created",
			write: func(_ context.Context, w http.ResponseWriter) {
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte("hello"))
			},
			wantLevel: "INFO",
			wantBytes: 5,
		},
		{
			name: "bad request",
			write: func(ctx context.Context, w http.ResponseWriter) {
				apihandler.WriteError(ctx, w, errs.ErrInvalidRequest)
			},
			wantLevel: "INFO",
			wantKind:  "invalid_request",
		},
		{
			name: "not found",
			write: func(ctx context.Context, w http.ResponseWriter) {
				apihandler.WriteError(ctx, w, errs.ErrChatNotFound)
			},
			wantLevel: "INFO",
			wantKind:  "chat_not_found",
		},
		{
			name: "conflict",
			write: func(ctx context.Context, w http.ResponseWriter) {
				apihandler.WriteError(ctx, w, errs.ErrConflict)
			},
			wantLevel: "INFO",
			wantKind:  "conflict",
		},
		{
			name: "unauthorized",
			write: func(ctx context.Context, w http.ResponseWriter) {
				apihandler.WriteError(ctx, w, errs.ErrUnauthorized)
			},
			wantLevel: "INFO",
			wantKind:  "unauthorized",
		},
		{
			name: "forbidden",
			write: func(ctx context.Context, w http.ResponseWriter) {
				apihandler.WriteError(ctx, w, errs.ErrForbidden)
			},
			wantLevel: "INFO",
			wantKind:  "forbidden",
		},
		{
			name: "internal",
			write: func(ctx context.Context, w http.ResponseWriter) {
				apihandler.WriteError(ctx, w, errs.ErrInternal)
			},
			wantLevel: "ERROR",
			wantKind:  "internal",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			buf := captureDefaultLogger(t)

			handler := Logger(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if info := requestinfo.FromContext(r.Context()); info != nil {
					info.SetUserID(userID)
				}
				tt.write(r.Context(), w)
			}))

			request := httptest.NewRequest(http.MethodGet, "/test?secret=query", nil)
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, request)

			allEntries := decodeLogEntries(t, buf)
			require.Len(t, allEntries, 1)

			entries := accessLogEntries(t, buf)
			require.Len(t, entries, 1)

			entry := entries[0]
			require.Equal(t, tt.wantLevel, entry["level"])
			require.Equal(t, "unmatched", entry["route"])
			require.NotContains(t, entry, "path")
			require.NotContains(t, buf.String(), "secret=query")

			requestID, ok := entry["request_id"].(string)
			require.True(t, ok)
			require.NotEmpty(t, requestID)

			require.Equal(t, userID.String(), entry["user_id"])

			if tt.wantBytes > 0 {
				require.Equal(t, tt.wantBytes, intField(t, entry, "bytes"))
			}
			if tt.wantKind != "" {
				require.Equal(t, tt.wantKind, entry["error_kind"])
			}
			if tt.wantLevel == "ERROR" {
				require.NotEmpty(t, entry["error"])

				errorType, ok := entry["error_type"].(string)
				require.True(t, ok, "error_type is missing for 5xx")
				require.NotEmpty(t, errorType)
			} else {
				require.Nil(t, entry["error"])
			}
		})
	}
}

func TestAuthAddsUserIDToAccessLogWithoutSeparateLog(t *testing.T) {
	buf := captureDefaultLogger(t)

	const (
		secret   = "test-secret"
		issuer   = "test-issuer"
		audience = "test-audience"
	)
	userID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000504")

	cfg := &config.Config{
		JWT: config.JWTConfig{
			SecretKey: secret,
			Issuer:    issuer,
			Audience:  audience,
		},
	}
	validator := auth.NewTokenValidator(cfg)

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, auth.UserClaims{
		ID: userID,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    issuer,
			Audience:  jwt.ClaimStrings{audience},
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute)),
		},
	})
	signedToken, err := token.SignedString([]byte(secret))
	require.NoError(t, err)

	var gotUserID uuid.UUID
	handler := Logger(Auth(validator)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUserID = auth.GetUserID(r.Context())
		w.WriteHeader(http.StatusNoContent)
	})))

	request := httptest.NewRequest(http.MethodGet, "/test", nil)
	request.Header.Set("Authorization", "Bearer "+signedToken)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	require.Equal(t, userID, gotUserID)

	entries := decodeLogEntries(t, buf)
	require.Len(t, entries, 1)
	require.Equal(t, userID.String(), entries[0]["user_id"])
}

func TestLogger5xxLogsSanitizedError(t *testing.T) {
	buf := captureDefaultLogger(t)

	handler := Logger(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		apihandler.WriteError(
			r.Context(),
			w,
			fmt.Errorf("%w: login=alice chat_name=secret-chat text=private-message", errs.ErrInternal),
		)
	}))

	request := httptest.NewRequest(http.MethodGet, "/test", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	entries := accessLogEntries(t, buf)
	require.Len(t, entries, 1)

	errorText, ok := entries[0]["error"].(string)
	require.True(t, ok, "error is missing for 5xx")
	require.Contains(t, errorText, "internal error")
	require.Contains(t, errorText, "[REDACTED]")

	errorType, ok := entries[0]["error_type"].(string)
	require.True(t, ok, "error_type is missing")
	require.NotEmpty(t, errorType)

	output := buf.String()
	for _, pii := range []string{"alice", "secret-chat", "private-message", "login="} {
		require.NotContains(t, output, pii)
	}
}

func TestLoggerUsesMatchedRoutePattern(t *testing.T) {
	buf := captureDefaultLogger(t)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /chats/{chatId}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	handler := Logger(mux)
	request := httptest.NewRequest(http.MethodGet, "/chats/018f95a6-8d28-7000-8000-000000000503", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	entries := accessLogEntries(t, buf)
	require.Len(t, entries, 1)
	require.Equal(t, "GET /chats/{chatId}", entries[0]["route"])
}

func TestLoggerRequestIDHeader(t *testing.T) {
	t.Run("valid incoming request id", func(t *testing.T) {
		buf := captureDefaultLogger(t)
		incoming := uuid.MustParse("018f95a6-8d28-7000-8000-000000000502")

		handler := Logger(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		}))
		request := httptest.NewRequest(http.MethodGet, "/test", nil)
		request.Header.Set("X-Request-ID", incoming.String())
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)

		require.Equal(t, incoming.String(), recorder.Header().Get("X-Request-ID"))

		entries := accessLogEntries(t, buf)
		require.Len(t, entries, 1)
		require.Equal(t, incoming.String(), entries[0]["request_id"])
	})

	t.Run("invalid incoming request id", func(t *testing.T) {
		buf := captureDefaultLogger(t)

		handler := Logger(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		}))
		request := httptest.NewRequest(http.MethodGet, "/test", nil)
		request.Header.Set("X-Request-ID", "not-a-uuid")
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)

		responseRequestID := recorder.Header().Get("X-Request-ID")
		_, err := uuid.Parse(responseRequestID)
		require.NoError(t, err)

		entries := accessLogEntries(t, buf)
		require.Len(t, entries, 1)
		require.Equal(t, responseRequestID, entries[0]["request_id"])
	})
}

type staticLimiter struct {
	decision ratelimiter.Decision
	err      error
	calls    int
}

func (s *staticLimiter) Allow(context.Context, string, string, ratelimiter.Rule) (ratelimiter.Decision, error) {
	s.calls++
	return s.decision, s.err
}

func TestLimitRateDoesNotLogAllowedRequestsAndLogs429(t *testing.T) {
	rule := ratelimiter.Rule{Class: "read", Rate: 20, Burst: 40}

	t.Run("allowed request has no rate limit noise", func(t *testing.T) {
		buf := captureDefaultLogger(t)
		limiter := &staticLimiter{decision: ratelimiter.Decision{
			Allowed:   true,
			Limit:     40,
			Remaining: 39,
			Reset:     time.Second,
		}}

		handler := Logger(LimitIP(limiter, rule)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		})))

		request := httptest.NewRequest(http.MethodGet, "/test", nil)
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)

		require.Equal(t, http.StatusNoContent, recorder.Code)
		require.Equal(t, "40", recorder.Header().Get("RateLimit-Limit"))
		require.Equal(t, "39", recorder.Header().Get("RateLimit-Remaining"))
		require.Equal(t, 1, limiter.calls)

		entries := decodeLogEntries(t, buf)
		require.Len(t, entries, 1)
		require.NotContains(t, entries[0], "rate_limit_scope")
	})

	t.Run("429 is warn with trusted client ip and limit", func(t *testing.T) {
		buf := captureDefaultLogger(t)
		limiter := &staticLimiter{decision: ratelimiter.Decision{
			Allowed:    false,
			Limit:      40,
			Remaining:  0,
			RetryAfter: 2 * time.Second,
			Reset:      3 * time.Second,
		}}

		handler := Logger(LimitIP(limiter, rule)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		})))

		request := httptest.NewRequest(http.MethodGet, "/rate", nil)
		request.RemoteAddr = "192.0.2.10:12345"
		request.Header.Set("X-Real-IP", "10.0.0.1")
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)

		require.Equal(t, http.StatusTooManyRequests, recorder.Code)
		require.Equal(t, "2", recorder.Header().Get("Retry-After"))
		require.Equal(t, "40", recorder.Header().Get("RateLimit-Limit"))
		require.Equal(t, "0", recorder.Header().Get("RateLimit-Remaining"))
		require.Equal(t, "3", recorder.Header().Get("RateLimit-Reset"))

		entries := accessLogEntries(t, buf)
		require.Len(t, entries, 1)

		entry := entries[0]
		require.Equal(t, "WARN", entry["level"])
		require.Equal(t, "rate_limited", entry["error_kind"])
		require.Equal(t, "10.0.0.1", entry["client_ip"])
		require.Equal(t, "ip", entry["rate_limit_scope"])
		require.Equal(t, "read", entry["rate_limit_class"])
		require.Equal(t, "unmatched", entry["route"])
		require.Equal(t, 20.0, entry["limit"])
	})

	t.Run("store error fails open with warn log", func(t *testing.T) {
		buf := captureDefaultLogger(t)
		limiter := &staticLimiter{err: fmt.Errorf("redis is down")}

		handler := Logger(LimitIP(limiter, rule)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		})))

		request := httptest.NewRequest(http.MethodGet, "/test", nil)
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)

		require.Equal(t, http.StatusNoContent, recorder.Code)
		var storeErr map[string]any
		for _, entry := range decodeLogEntries(t, buf) {
			if entry["msg"] == "rate_limit_store_error" {
				storeErr = entry
			}
		}
		require.NotNil(t, storeErr)
		require.Equal(t, "WARN", storeErr["level"])
		require.Equal(t, "ip", storeErr["scope"])
		require.Equal(t, "read", storeErr["class"])
	})
}

func TestLoggerWrapperSupportsWebSocketUpgrade(t *testing.T) {
	buf := captureDefaultLogger(t)

	var upgrader websocket.Upgrader
	upgraded := make(chan struct{})
	completed := make(chan struct{})

	wrapped := Logger(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			http.Error(w, "upgrade failed", http.StatusInternalServerError)
			return
		}
		close(upgraded)
		_ = conn.Close()
	}))

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		wrapped.ServeHTTP(w, r)
		close(completed)
	}))
	defer server.Close()

	wsURL := "ws" + strings.TrimPrefix(server.URL, "http")
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	require.NoError(t, err)
	_ = conn.Close()

	<-upgraded
	<-completed

	entries := accessLogEntries(t, buf)
	require.Len(t, entries, 1)
	require.Equal(t, http.StatusSwitchingProtocols, intField(t, entries[0], "status"))
}
