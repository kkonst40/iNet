package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/kkonst40/svc-profile/internal/api/requestinfo"
)

func WriteJSON(ctx context.Context, w http.ResponseWriter, statusCode int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)

	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.ErrorContext(ctx, "json_encode_failed", "error", err)
	}
}

func WriteError(ctx context.Context, w http.ResponseWriter, err error) {
	statusCode, resp := mapError(err)
	kind := errorKind(err)

	info := requestinfo.FromContext(ctx)
	if info != nil {
		info.SetError(kind, err)
	} else if statusCode >= http.StatusInternalServerError {
		slog.ErrorContext(
			ctx,
			"http_error",
			"status", statusCode,
			"error_kind", kind,
			"error_type", fmt.Sprintf("%T", err),
			"error", err,
		)
	}

	WriteJSON(ctx, w, statusCode, resp)
}
