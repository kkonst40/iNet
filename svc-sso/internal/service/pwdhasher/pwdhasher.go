package pwdhasher

import (
	"time"

	"github.com/kkonst40/svc-sso/internal/observability/metrics"
	"golang.org/x/crypto/bcrypt"
)

type PasswordHasher struct{}

func New() *PasswordHasher {
	return &PasswordHasher{}
}

func (h *PasswordHasher) GeneratePwdHash(password string) (string, error) {
	start := time.Now()
	defer func() {
		metrics.ObservePasswordHash("hash", time.Since(start))
	}()

	hash, err := bcrypt.GenerateFromPassword(
		[]byte(password),
		bcrypt.DefaultCost,
	)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

func (h *PasswordHasher) VerifyPwd(password string, passwordHash string) bool {
	start := time.Now()
	defer func() {
		metrics.ObservePasswordHash("verify", time.Since(start))
	}()

	err := bcrypt.CompareHashAndPassword(
		[]byte(passwordHash),
		[]byte(password),
	)
	return err == nil
}
