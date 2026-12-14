package repository

import "errors"

var (
	ErrNotFound  = errors.New("not found")
	ErrDatabase  = errors.New("database error")
	ErrConflict  = errors.New("conflict")
	ErrForbidden = errors.New("forbidden")
)
