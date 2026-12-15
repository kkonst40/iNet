package handler

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/kkonst40/svc-sso/internal/api/requestinfo"
)

func WriteJSON(ctx context.Context, w http.ResponseWriter, statusCode int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)

	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.ErrorContext(ctx, "json_encode_failed", "error", err)
	}
}

func WriteError(
	ctx context.Context,
	w http.ResponseWriter,
	statusCode int,
	message string,
	kind string,
	err error,
) {
	if info := requestinfo.FromContext(ctx); info != nil {
		info.SetError(kind, err)
	} else if statusCode >= http.StatusInternalServerError {
		slog.ErrorContext(
			ctx,
			"http_error",
			"status", statusCode,
			"error_kind", kind,
			"error", err,
		)
	}

	http.Error(w, message, statusCode)
}
