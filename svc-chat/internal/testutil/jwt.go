package testutil

import (
	"testing"
	"time"
	"uuid"

	"github.com/golang-jwt/jwt/v5"
)

type TokenOptions struct {
	Secret     string
	Issuer     string
	Audience   string
	UserID     uuid.UUID
	SessionID  uuid.UUID
	UserName   string
	ExpiresAt  time.Time
	NotBefore  time.Time
	SigningAlg jwt.SigningMethod
}

func SignToken(t *testing.T, opts TokenOptions) string {
	t.Helper()

	method := opts.SigningAlg
	if method == nil {
		method = jwt.SigningMethodHS256
	}

	claims := jwt.MapClaims{
		"iss":      opts.Issuer,
		"aud":      opts.Audience,
		"id":       opts.UserID.String(),
		"sid":      opts.SessionID.String(),
		"userName": opts.UserName,
	}
	if !opts.ExpiresAt.IsZero() {
		claims["exp"] = opts.ExpiresAt.Unix()
	}
	if !opts.NotBefore.IsZero() {
		claims["nbf"] = opts.NotBefore.Unix()
	}

	return SignClaims(t, claims, opts.Secret, method)
}

func SignClaims(t *testing.T, claims jwt.Claims, secret string, method jwt.SigningMethod) string {
	t.Helper()

	if method == nil {
		method = jwt.SigningMethodHS256
	}

	token := jwt.NewWithClaims(method, claims)
	signed, err := token.SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}

	return signed
}
