package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/kkonst40/svc-profile/internal/config"
	errs "github.com/kkonst40/svc-profile/internal/domain/errors"
)

// RequestValidator combines DTO validation with the request-body size limit.
type RequestValidator struct {
	*validator.Validate
	maxBodyBytes int64
}

// NewValidator creates a request validator using the configured default body limit.
func NewValidator() *RequestValidator {
	return NewValidatorWithMaxBodyBytes(config.DefaultMaxRequestBodyBytes)
}

// NewValidatorWithMaxBodyBytes creates a validator that also enforces a
// maximum size for JSON request bodies.
func NewValidatorWithMaxBodyBytes(maxBodyBytes int64) *RequestValidator {
	v := validator.New(validator.WithRequiredStructEnabled())

	if err := v.RegisterValidation("nonblank", func(fl validator.FieldLevel) bool {
		return fl.Field().Kind() == reflect.String && strings.TrimSpace(fl.Field().String()) != ""
	}); err != nil {
		panic(fmt.Sprintf("register nonblank validation: %v", err))
	}

	if err := v.RegisterValidation("birthdate", validateBirthDate); err != nil {
		panic(fmt.Sprintf("register birthdate validation: %v", err))
	}

	v.RegisterTagNameFunc(func(fld reflect.StructField) string {
		name := strings.SplitN(fld.Tag.Get("json"), ",", 2)[0]
		if name == "-" {
			return ""
		}
		if name == "" {
			return fld.Name
		}
		return name
	})

	return &RequestValidator{
		Validate:     v,
		maxBodyBytes: maxBodyBytes,
	}
}

func validateBirthDate(fl validator.FieldLevel) bool {
	value := fl.Field().String()
	if value == "" {
		return true
	}

	date, err := time.Parse("2006-01-02", value)
	if err != nil {
		return false
	}

	now := time.Now().UTC()
	minDate := time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)

	return !date.After(now) && !date.Before(minDate)
}

func HandleValidationErr(err error) error {
	if err == nil {
		return nil
	}

	var maxBytesErr *http.MaxBytesError
	if errors.As(err, &maxBytesErr) {
		return newRequestBodyTooLargeError(maxBytesErr.Limit)
	}

	if ve, ok := errors.AsType[validator.ValidationErrors](err); ok {
		violations := make([]fieldViolation, 0, len(ve))
		for _, fe := range ve {
			field := fe.Field()
			if field == "" {
				field = "body"
			}
			violations = append(violations, fieldViolation{
				Field:    field,
				Rule:     fe.Tag(),
				Expected: expectedValue(fe),
			})
		}

		return &requestValidationError{violations: violations}
	}

	if typeErr, ok := errors.AsType[*json.UnmarshalTypeError](err); ok {
		field := typeErr.Field
		if field == "" {
			field = "body"
		}

		expected := typeErr.Type.String()
		if strings.HasSuffix(expected, ".UUID") {
			expected = "a UUID string"
		}

		return newRequestValidationError(field, "type", expected)
	}

	const unknownFieldPrefix = `json: unknown field "`
	message := err.Error()
	if strings.HasPrefix(message, unknownFieldPrefix) && strings.HasSuffix(message, `"`) {
		field := strings.TrimSuffix(strings.TrimPrefix(message, unknownFieldPrefix), `"`)
		return newRequestValidationError(
			field,
			"unknown",
			"a field defined by the request schema",
		)
	}

	var syntaxErr *json.SyntaxError
	if errors.As(err, &syntaxErr) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return newRequestValidationError("body", "json", "a valid JSON object")
	}

	return fmt.Errorf("%w: body", errs.ErrInvalidRequest)
}

type requestValidationError struct {
	violations []fieldViolation
	statusCode int
	message    string
}

func (e *requestValidationError) Error() string {
	if e.message != "" {
		return e.message
	}
	return "request validation failed"
}

func (e *requestValidationError) Unwrap() error {
	return errs.ErrInvalidRequest
}

func newRequestValidationError(field, rule, expected string) error {
	return &requestValidationError{
		violations: []fieldViolation{{
			Field:    field,
			Rule:     rule,
			Expected: expected,
		}},
	}
}

func newRequestBodyTooLargeError(limit int64) error {
	return &requestValidationError{
		statusCode: http.StatusRequestEntityTooLarge,
		message:    "request body too large",
		violations: []fieldViolation{{
			Field:    "body",
			Rule:     "max_bytes",
			Expected: fmt.Sprintf("at most %d bytes", limit),
		}},
	}
}

func expectedValue(fe validator.FieldError) string {
	switch fe.Tag() {
	case "required":
		switch fe.Kind() {
		case reflect.String:
			return "a non-empty string"
		case reflect.Slice, reflect.Array, reflect.Map:
			return "at least one item"
		default:
			return "a value is required"
		}
	case "nonblank":
		return "a non-blank string"
	case "birthdate":
		return "a valid past date in YYYY-MM-DD format"
	case "oneof":
		return "one of: " + strings.Join(strings.Fields(fe.Param()), ", ")
	case "min":
		return "at least " + fe.Param()
	case "max":
		return "at most " + fe.Param()
	case "len":
		return "exactly " + fe.Param()
	case "email":
		return "a valid email address"
	case "uuid":
		return "a valid UUID"
	default:
		return "a value satisfying the " + fe.Tag() + " rule"
	}
}
