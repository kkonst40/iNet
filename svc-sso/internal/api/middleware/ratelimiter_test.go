package middleware

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/require"

	"github.com/kkonst40/svc-sso/internal/api/limit/ratelimiter"
	"github.com/kkonst40/svc-sso/internal/service/auth"
)

type recordingLimiter struct {
	calls    []limiterCall
	decision ratelimiter.Decision
	err      error
}

type limiterCall struct {
	scope   string
	subject string
	rule    ratelimiter.Rule
}

func (l *recordingLimiter) Allow(_ context.Context, scope, subject string, rule ratelimiter.Rule) (ratelimiter.Decision, error) {
	l.calls = append(l.calls, limiterCall{scope: scope, subject: subject, rule: rule})
	if l.err != nil {
		return ratelimiter.Decision{}, l.err
	}
	return l.decision, nil
}

func TestLimitLoginKeyUsesHashedLoginAndPreservesBody(t *testing.T) {
	limiter := &recordingLimiter{decision: ratelimiter.Decision{Allowed: true, Limit: 3, Remaining: 2}}
	rule := ratelimiter.Rule{Class: "auth_login_key", Rate: 5.0 / 60, Burst: 3}

	var gotBody string
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		gotBody = string(data)
		w.WriteHeader(http.StatusNoContent)
	})

	handler := LimitLoginKey(limiter, rule)(next)
	request := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(`{"login":"  Alice_1 ","password":"secret"}`))
	request.Header.Set("X-Real-IP", "10.0.0.7")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusNoContent, recorder.Code)
	require.Equal(t, `{"login":"  Alice_1 ","password":"secret"}`, gotBody)
	require.Len(t, limiter.calls, 1)

	call := limiter.calls[0]
	require.Equal(t, "auth_login", call.scope)
	require.Equal(t, rule, call.rule)

	sum := sha256.Sum256([]byte("alice_1"))
	wantSubject := "10.0.0.7:" + hex.EncodeToString(sum[:])
	require.Equal(t, wantSubject, call.subject)
	require.NotContains(t, call.subject, "alice")
}

func TestLimitLoginKeyRejectsWithRetryAfter(t *testing.T) {
	limiter := &recordingLimiter{decision: ratelimiter.Decision{
		Allowed:    false,
		Limit:      3,
		Remaining:  0,
		RetryAfter: 3 * time.Second,
		Reset:      5 * time.Second,
	}}
	rule := ratelimiter.Rule{Class: "auth_login_key", Rate: 1.0 / 60, Burst: 3}

	nextCalled := false
	handler := LimitLoginKey(limiter, rule)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		nextCalled = true
		w.WriteHeader(http.StatusNoContent)
	}))

	request := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(`{"login":"alice"}`))
	request.Header.Set("X-Real-IP", "10.0.0.7")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	require.False(t, nextCalled)
	require.Equal(t, http.StatusTooManyRequests, recorder.Code)
	require.Equal(t, "3", recorder.Header().Get("Retry-After"))
	require.Equal(t, "3", recorder.Header().Get("RateLimit-Limit"))
	require.Equal(t, "0", recorder.Header().Get("RateLimit-Remaining"))
}

func TestLimitUsesUserSubject(t *testing.T) {
	limiter := &recordingLimiter{decision: ratelimiter.Decision{Allowed: true, Limit: 10}}
	rule := ratelimiter.Rule{Class: "read", Rate: 20, Burst: 40}
	userID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000501")

	handler := LimitUser(limiter, rule)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	request := httptest.NewRequest(http.MethodGet, "/me", nil)
	request = request.WithContext(auth.ContextWithUserID(request.Context(), userID))
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusNoContent, recorder.Code)
	require.Len(t, limiter.calls, 1)
	require.Equal(t, "user", limiter.calls[0].scope)
	require.Equal(t, userID.String(), limiter.calls[0].subject)
}
