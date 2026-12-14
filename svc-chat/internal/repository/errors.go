package repository

import (
	"errors"
	"fmt"

	errs "github.com/kkonst40/svc-chat/internal/domain/errors"
)

var (
	ErrNotFound = errors.New("sql: no rows in result set")

	// Infrastructure errors carry a domain-level classification so the API
	// layer can map them without importing the repository package.
	ErrDuplicate = fmt.Errorf("%w: duplicate not allowed", errs.ErrConflict)
	ErrDatabase  = fmt.Errorf("%w: sql: internal error", errs.ErrDatabase)
	ErrLastOwner = fmt.Errorf("%w: chat must keep at least one owner", errs.ErrConflict)
)
