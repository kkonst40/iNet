package auth

import (
	"context"
	"fmt"
	"uuid"

	"github.com/golang-jwt/jwt/v5"
	"github.com/kkonst40/svc-profile/internal/config"
)

type ctxKey int

const (
	userIDKey ctxKey = iota
	loginKey
)

func GetUserID(ctx context.Context) uuid.UUID {
	return ctx.Value(userIDKey).(uuid.UUID)
}

func GetLogin(ctx context.Context) string {
	login, _ := ctx.Value(loginKey).(string)
	return login
}

func ContextWithUser(ctx context.Context, userID uuid.UUID, login string) context.Context {
	ctx = context.WithValue(ctx, userIDKey, userID)
	return context.WithValue(ctx, loginKey, login)
}

type UserClaims struct {
	ID        uuid.UUID `json:"id"`
	UserName  string    `json:"userName"`
	SessionID uuid.UUID `json:"sid"`
	jwt.RegisteredClaims
}

type TokenValidator struct {
	secretKey []byte
	issuer    string
	audience  string
}

func NewTokenValidator(cfg *config.Config) *TokenValidator {
	return &TokenValidator{
		secretKey: []byte(cfg.JWT.SecretKey),
		issuer:    cfg.JWT.Issuer,
		audience:  cfg.JWT.Audience,
	}
}

func (v *TokenValidator) ValidateToken(tokenString string) (*UserClaims, error) {
	claims := &UserClaims{}

	token, err := jwt.ParseWithClaims(
		tokenString,
		claims,
		func(token *jwt.Token) (any, error) {
			if token.Method != jwt.SigningMethodHS256 {
				return nil, jwt.ErrSignatureInvalid
			}
			return v.secretKey, nil
		},
		jwt.WithIssuer(v.issuer),
		jwt.WithAudience(v.audience),
	)
	if err != nil {
		return nil, err
	}

	if !token.Valid {
		return nil, jwt.ErrTokenInvalidClaims
	}
	if claims.ID == uuid.Nil() || claims.UserName == "" {
		return nil, fmt.Errorf("%w: missing identity claims", jwt.ErrTokenInvalidClaims)
	}

	return claims, nil
}
