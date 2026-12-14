package handler

import (
	"net/http"
	"strconv"
	"uuid"
)

const (
	DefaultPageSize = 20
	MaxPageSize     = 100
)

// ParsePageSize returns count from the query string, clamped to defaults.
func ParsePageSize(r *http.Request) int {
	raw := r.URL.Query().Get("count")
	if raw == "" {
		return DefaultPageSize
	}

	count, err := strconv.Atoi(raw)
	if err != nil || count <= 0 {
		return DefaultPageSize
	}

	return min(count, MaxPageSize)
}

// ParseCursor parses an optional UUID cursor from the query string. An empty
// value yields uuid.Nil(), which repositories treat as "from the beginning".
func ParseCursor(r *http.Request, param string) (uuid.UUID, error) {
	raw := r.URL.Query().Get(param)
	if raw == "" {
		return uuid.Nil(), nil
	}

	return uuid.Parse(raw)
}
