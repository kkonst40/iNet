package repository

import (
	"testing"

	"github.com/stretchr/testify/require"

	errs "github.com/kkonst40/svc-chat/internal/domain/errors"
)

func TestInfrastructureErrorsCarryDomainClassification(t *testing.T) {
	require.ErrorIs(t, ErrDatabase, errs.ErrDatabase)
	require.ErrorIs(t, ErrDuplicate, errs.ErrConflict)
	require.ErrorIs(t, ErrLastOwner, errs.ErrConflict)
}
