package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/kkonst40/svc-media/internal/api/requestinfo"
	errs "github.com/kkonst40/svc-media/internal/domain/errors"
)

func WriteJSON(ctx context.Context, w http.ResponseWriter, statusCode int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)

	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.ErrorContext(ctx, "json_encode_failed", "error", err)
	}
}

func WriteError(ctx context.Context, w http.ResponseWriter, err error) {
	statusCode, message := mapError(err)

	if info := requestinfo.FromContext(ctx); info != nil {
		info.SetError(errorKind(err), err)
	} else if statusCode >= http.StatusInternalServerError {
		slog.ErrorContext(ctx, "http_error", "status", statusCode, "error", err)
	}

	WriteJSON(ctx, w, statusCode, map[string]string{"message": message})
}

func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(dst); err != nil {
		return fmt.Errorf("%w: invalid JSON body: %w", errs.ErrInvalidRequest, err)
	}

	return nil
}
