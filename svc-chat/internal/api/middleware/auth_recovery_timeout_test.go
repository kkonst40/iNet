package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kkonst40/svc-chat/internal/config"
	"github.com/kkonst40/svc-chat/internal/service/auth"
	"github.com/kkonst40/svc-chat/internal/testutil"
)

func TestAuth_RejectsMissingHeader(t *testing.T) {
	validator := auth.NewTokenValidator(&config.Config{JWT: config.JWTConfig{
		SecretKey: "secret", Issuer: "issuer", Audience: "audience",
	}})

	handler := Auth(validator)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/test", nil))

	require.Equal(t, http.StatusUnauthorized, recorder.Code)
}

func TestAuth_RejectsMalformedHeader(t *testing.T) {
	validator := auth.NewTokenValidator(&config.Config{JWT: config.JWTConfig{
		SecretKey: "secret", Issuer: "issuer", Audience: "audience",
	}})

	handler := Auth(validator)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	for _, header := range []string{"", "Basic dXNlcjpwYXNz", "Bearer", "Bearer "} {
		request := httptest.NewRequest(http.MethodGet, "/test", nil)
		request.Header.Set("Authorization", header)
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)

		require.Equal(t, http.StatusUnauthorized, recorder.Code, "header %q", header)
	}
}

func TestAuth_RejectsInvalidToken(t *testing.T) {
	validator := auth.NewTokenValidator(&config.Config{JWT: config.JWTConfig{
		SecretKey: "secret", Issuer: "issuer", Audience: "audience",
	}})

	handler := Auth(validator)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	request := httptest.NewRequest(http.MethodGet, "/test", nil)
	testutil.WithBearerAuth(request, "not-a-token")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusUnauthorized, recorder.Code)
}

func TestAuth_RejectsExpiredToken(t *testing.T) {
	const secret = "secret"
	validator := auth.NewTokenValidator(&config.Config{JWT: config.JWTConfig{
		SecretKey: secret, Issuer: "issuer", Audience: "audience",
	}})

	token := testutil.SignToken(t, testutil.TokenOptions{
		Secret: secret, Issuer: "issuer", Audience: "audience",
		UserID: testutil.UserID, SessionID: testutil.SessionID,
		ExpiresAt: time.Now().Add(-time.Minute),
	})

	handler := Auth(validator)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	request := httptest.NewRequest(http.MethodGet, "/test", nil)
	testutil.WithBearerAuth(request, token)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusUnauthorized, recorder.Code)
}

func TestAuth_AcceptsValidToken(t *testing.T) {
	const secret = "secret"
	validator := auth.NewTokenValidator(&config.Config{JWT: config.JWTConfig{
		SecretKey: secret, Issuer: "issuer", Audience: "audience",
	}})

	token := testutil.SignToken(t, testutil.TokenOptions{
		Secret: secret, Issuer: "issuer", Audience: "audience",
		UserID: testutil.UserID, SessionID: testutil.SessionID,
		ExpiresAt: time.Now().Add(time.Hour),
	})

	var gotUserID string
	handler := Auth(validator)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUserID = auth.GetUserID(r.Context()).String()
		w.WriteHeader(http.StatusNoContent)
	}))

	request := httptest.NewRequest(http.MethodGet, "/test", nil)
	testutil.WithBearerAuth(request, token)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusNoContent, recorder.Code)
	require.Equal(t, testutil.UserID.String(), gotUserID)
}

func TestRecovery_ReturnsInternalServerError(t *testing.T) {
	handler := Recovery(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom")
	}))

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/test", nil))

	require.Equal(t, http.StatusInternalServerError, recorder.Code)
}

func TestTimeout_ReturnsServiceUnavailable(t *testing.T) {
	release := make(chan struct{})
	t.Cleanup(func() {
		close(release)
	})

	handler := Timeout(10 * time.Millisecond)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		<-release
		w.WriteHeader(http.StatusNoContent)
	}))

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/test", nil))

	require.Equal(t, http.StatusServiceUnavailable, recorder.Code)
}
