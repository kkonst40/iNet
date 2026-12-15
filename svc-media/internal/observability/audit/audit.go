package audit

import (
	"context"
	"log/slog"
)

// Success records a successful business action. Attributes are passed as
// typed slog.Attr values so a malformed key/value pair cannot compile.
func Success(ctx context.Context, action string, attrs ...slog.Attr) {
	base := []slog.Attr{
		slog.Bool("audit", true),
		slog.String("action", action),
		slog.String("result", "success"),
	}

	slog.LogAttrs(ctx, slog.LevelInfo, "audit_event", append(base, attrs...)...)
}
