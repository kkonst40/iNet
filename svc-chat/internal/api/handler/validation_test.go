package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	errs "github.com/kkonst40/svc-chat/internal/domain/errors"
)

func TestHandleValidationErrReturnsFieldRules(t *testing.T) {
	type request struct {
		Name      string   `json:"name" validate:"nonblank"`
		Role      string   `json:"role" validate:"required,oneof=common admin owner"`
		UserNames []string `json:"user_names" validate:"required,dive,nonblank"`
	}

	err := NewValidator().Struct(request{
		Name:      "   ",
		Role:      "superadmin",
		UserNames: []string{"alice", " "},
	})
	require.Error(t, err)

	validationErr := HandleValidationErr(err)
	require.ErrorIs(t, validationErr, errs.ErrInvalidRequest)

	status, response := mapError(validationErr)
	require.Equal(t, http.StatusBadRequest, status)
	require.Equal(t, "request validation failed", response.Message)
	require.ElementsMatch(t, []fieldViolation{
		{Field: "name", Rule: "nonblank", Expected: "a non-blank string"},
		{Field: "role", Rule: "oneof", Expected: "one of: common, admin, owner"},
		{Field: "user_names[1]", Rule: "nonblank", Expected: "a non-blank string"},
	}, response.Errors)
}

func TestHandleValidationErrReportsJSONTypeMismatch(t *testing.T) {
	type request struct {
		Name string `json:"name"`
	}

	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":42}`))
	var body request
	err := BindJSON(httptest.NewRecorder(), req, &body, NewValidator())
	require.Error(t, err)

	status, response := mapError(HandleValidationErr(err))
	require.Equal(t, http.StatusBadRequest, status)
	require.Equal(t, []fieldViolation{
		{Field: "name", Rule: "type", Expected: "string"},
	}, response.Errors)
}

func TestHandleValidationErrReportsUnknownJSONField(t *testing.T) {
	type request struct {
		Name string `json:"name"`
	}

	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"extra":true}`))
	var body request
	err := BindJSON(httptest.NewRecorder(), req, &body, NewValidator())
	require.Error(t, err)

	_, response := mapError(HandleValidationErr(err))
	require.Equal(t, []fieldViolation{
		{
			Field:    "extra",
			Rule:     "unknown",
			Expected: "a field defined by the request schema",
		},
	}, response.Errors)
}

func TestHandleValidationErrReportsMalformedJSON(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":`))
	var body struct {
		Name string `json:"name"`
	}
	err := BindJSON(httptest.NewRecorder(), req, &body, NewValidator())
	require.Error(t, err)

	_, response := mapError(HandleValidationErr(err))
	require.Equal(t, []fieldViolation{
		{Field: "body", Rule: "json", Expected: "a valid JSON object"},
	}, response.Errors)
}

func TestBindJSONEnforcesConfiguredBodyLimit(t *testing.T) {
	type request struct {
		Name string `json:"name"`
	}

	body := `{"name":"alice"}`
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	req.ContentLength = -1
	err := BindJSON(
		httptest.NewRecorder(),
		req,
		&request{},
		NewValidatorWithMaxBodyBytes(int64(len(body)-1)),
	)
	require.Error(t, err)

	status, response := mapError(HandleValidationErr(err))
	require.Equal(t, http.StatusRequestEntityTooLarge, status)
	require.Equal(t, "request body too large", response.Message)
	require.Equal(t, []fieldViolation{
		{
			Field:    "body",
			Rule:     "max_bytes",
			Expected: "at most 15 bytes",
		},
	}, response.Errors)
}

func TestBindJSONAcceptsBodyAtConfiguredLimit(t *testing.T) {
	type request struct {
		Name string `json:"name"`
	}

	body := `{"name":"alice"}`
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	err := BindJSON(
		httptest.NewRecorder(),
		req,
		&request{},
		NewValidatorWithMaxBodyBytes(int64(len(body))),
	)
	require.NoError(t, err)
}

func TestValidationErrorResponseJSONShape(t *testing.T) {
	validationErr := newRequestValidationError("role", "oneof", "one of: common, admin, owner")
	_, response := mapError(validationErr)

	data, err := json.Marshal(response)
	require.NoError(t, err)
	require.JSONEq(t, `{
		"message": "request validation failed",
		"errors": [
			{
				"field": "role",
				"rule": "oneof",
				"expected": "one of: common, admin, owner"
			}
		]
	}`, string(data))
}
