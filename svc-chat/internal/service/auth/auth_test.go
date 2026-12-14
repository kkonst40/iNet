package auth

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"

	"github.com/kkonst40/svc-chat/internal/config"
	"github.com/kkonst40/svc-chat/internal/testutil"
)

const (
	testSecret   = "test-secret"
	testIssuer   = "test-issuer"
	testAudience = "test-audience"
)

func newTestValidator() *TokenValidator {
	return NewTokenValidator(&config.Config{
		JWT: config.JWTConfig{
			SecretKey: testSecret,
			Issuer:    testIssuer,
			Audience:  testAudience,
		},
	})
}

func validTokenOptions() testutil.TokenOptions {
	return testutil.TokenOptions{
		Secret:    testSecret,
		Issuer:    testIssuer,
		Audience:  testAudience,
		UserID:    testutil.UserID,
		SessionID: testutil.SessionID,
		UserName:  "alice",
		ExpiresAt: time.Now().Add(time.Hour),
	}
}

func TestValidateToken_ValidToken(t *testing.T) {
	validator := newTestValidator()
	token := testutil.SignToken(t, validTokenOptions())

	got, err := validator.ValidateToken(token)
	require.NoError(t, err)
	require.Equal(t, testutil.UserID, got)
}

func TestValidateToken_RejectsExpiredToken(t *testing.T) {
	validator := newTestValidator()
	opts := validTokenOptions()
	opts.ExpiresAt = time.Now().Add(-time.Minute)

	_, err := validator.ValidateToken(testutil.SignToken(t, opts))
	require.Error(t, err)
}

func TestValidateToken_RejectsWrongAlgorithm(t *testing.T) {
	validator := newTestValidator()
	opts := validTokenOptions()
	opts.SigningAlg = jwt.SigningMethodHS512

	_, err := validator.ValidateToken(testutil.SignToken(t, opts))
	require.Error(t, err)
}

func TestValidateToken_RejectsWrongSignature(t *testing.T) {
	validator := newTestValidator()
	opts := validTokenOptions()
	opts.Secret = "other-secret"

	_, err := validator.ValidateToken(testutil.SignToken(t, opts))
	require.Error(t, err)
}

func TestValidateToken_RejectsWrongIssuer(t *testing.T) {
	validator := newTestValidator()
	opts := validTokenOptions()
	opts.Issuer = "other-issuer"

	_, err := validator.ValidateToken(testutil.SignToken(t, opts))
	require.Error(t, err)
}

func TestValidateToken_RejectsWrongAudience(t *testing.T) {
	validator := newTestValidator()
	opts := validTokenOptions()
	opts.Audience = "other-audience"

	_, err := validator.ValidateToken(testutil.SignToken(t, opts))
	require.Error(t, err)
}

// The current contract returns uuid.Nil() for a cryptographically valid token
// without an id claim. This documents the existing behavior; tightening it
// belongs to the auth/security regression phase.
func TestValidateToken_MissingIDReturnsNil(t *testing.T) {
	validator := newTestValidator()
	token := testutil.SignClaims(t, jwt.MapClaims{
		"iss": testIssuer,
		"aud": testAudience,
		"sid": testutil.SessionID.String(),
		"exp": time.Now().Add(time.Hour).Unix(),
	}, testSecret, jwt.SigningMethodHS256)

	got, err := validator.ValidateToken(token)
	require.NoError(t, err)
	require.Equal(t, uuid.Nil(), got)
}

func TestValidateToken_MissingSessionIDIsCurrentlyAccepted(t *testing.T) {
	validator := newTestValidator()
	token := testutil.SignClaims(t, jwt.MapClaims{
		"iss": testIssuer,
		"aud": testAudience,
		"id":  testutil.UserID.String(),
		"exp": time.Now().Add(time.Hour).Unix(),
	}, testSecret, jwt.SigningMethodHS256)

	got, err := validator.ValidateToken(token)
	require.NoError(t, err)
	require.Equal(t, testutil.UserID, got)
}

func TestUserIDContextRoundTrip(t *testing.T) {
	ctx := ContextWithUserID(context.Background(), testutil.UserID)

	require.Equal(t, testutil.UserID, GetUserID(ctx))
}
