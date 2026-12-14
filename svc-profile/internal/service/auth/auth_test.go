package auth

import (
	"testing"
	"time"
	"uuid"

	"github.com/golang-jwt/jwt/v5"
	"github.com/kkonst40/svc-profile/internal/config"
)

func TestValidateTokenReturnsIdentityClaims(t *testing.T) {
	cfg := &config.Config{
		JWT: config.JWTConfig{
			SecretKey: "test-secret",
			Issuer:    "test-issuer",
			Audience:  "test-audience",
		},
	}
	validator := NewTokenValidator(cfg)
	userID := uuid.NewV7()

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, UserClaims{
		ID:       userID,
		UserName: "alice",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    cfg.JWT.Issuer,
			Audience:  []string{cfg.JWT.Audience},
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	})

	signed, err := token.SignedString([]byte(cfg.JWT.SecretKey))
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}

	claims, err := validator.ValidateToken(signed)
	if err != nil {
		t.Fatalf("ValidateToken() error = %v", err)
	}
	if claims.ID != userID {
		t.Fatalf("ID = %v, want %v", claims.ID, userID)
	}
	if claims.UserName != "alice" {
		t.Fatalf("UserName = %q, want alice", claims.UserName)
	}
}

func TestValidateTokenRejectsWrongAudience(t *testing.T) {
	cfg := &config.Config{
		JWT: config.JWTConfig{
			SecretKey: "test-secret",
			Issuer:    "test-issuer",
			Audience:  "test-audience",
		},
	}
	validator := NewTokenValidator(cfg)

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, UserClaims{
		ID:       uuid.NewV7(),
		UserName: "alice",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    cfg.JWT.Issuer,
			Audience:  []string{"other-audience"},
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	})

	signed, err := token.SignedString([]byte(cfg.JWT.SecretKey))
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}

	if _, err := validator.ValidateToken(signed); err == nil {
		t.Fatal("ValidateToken() error = nil, want audience validation error")
	}
}
