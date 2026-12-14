package testutil

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
)

func NewJSONRequest(method, target, body string) *http.Request {
	return httptest.NewRequest(method, target, strings.NewReader(body))
}

func WithContext(r *http.Request, ctx context.Context) *http.Request {
	return r.WithContext(ctx)
}

func WithCookie(r *http.Request, name, value string) *http.Request {
	r.AddCookie(&http.Cookie{Name: name, Value: value})

	return r
}

func WithBearerAuth(r *http.Request, token string) *http.Request {
	r.Header.Set("Authorization", "Bearer "+token)

	return r
}

func WithPathValues(r *http.Request, values map[string]string) *http.Request {
	for key, value := range values {
		r.SetPathValue(key, value)
	}

	return r
}
