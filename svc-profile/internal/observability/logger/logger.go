// Package logger configures the application's structured logger.
package logger

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"regexp"
	"runtime/debug"
	"strings"
	"uuid"
)

const (
	serviceName = "svc-profile"
	redacted    = "[REDACTED]"
)

// Version can be overridden at build time with:
// -ldflags "-X github.com/kkonst40/svc-profile/internal/observability/logger.Version=<version>"
var Version string

type ctxKey struct{}

var requestIDKey = ctxKey{}

func ContextWithRequestID(ctx context.Context, requestID uuid.UUID) context.Context {
	return context.WithValue(ctx, requestIDKey, requestID.String())
}

// Secret marks a value as sensitive. It is never written to logs.
// Use it for credentials, message text and other user-provided data.
type Secret string

func (Secret) LogValue() slog.Value {
	return slog.StringValue(redacted)
}

type ContextHandler struct {
	slog.Handler
}

func (h *ContextHandler) Handle(ctx context.Context, r slog.Record) error {
	if ctx != nil {
		if id, ok := ctx.Value(requestIDKey).(string); ok && id != "" {
			r.AddAttrs(slog.String("request_id", id))
		}
	}

	return h.Handler.Handle(ctx, r)
}

func (h *ContextHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &ContextHandler{Handler: h.Handler.WithAttrs(attrs)}
}

func (h *ContextHandler) WithGroup(name string) slog.Handler {
	return &ContextHandler{Handler: h.Handler.WithGroup(name)}
}

// New builds a logger for the given environment. A non-empty level overrides
// the environment default (debug in dev, info in prod).
func New(env, level string, w io.Writer) (*slog.Logger, error) {
	if w == nil {
		return nil, fmt.Errorf("logger writer is nil")
	}

	logLevel, err := resolveLevel(env, level)
	if err != nil {
		return nil, err
	}

	opts := &slog.HandlerOptions{
		Level:       logLevel,
		AddSource:   env == "dev",
		ReplaceAttr: replaceAttr,
	}

	var handler slog.Handler
	if env == "prod" {
		handler = slog.NewJSONHandler(w, opts)
	} else {
		handler = slog.NewTextHandler(w, opts)
	}

	handler = handler.WithAttrs([]slog.Attr{
		slog.String("service", serviceName),
		slog.String("env", env),
		slog.String("version", buildVersion()),
		slog.String("instance", instanceName()),
	})

	return slog.New(&ContextHandler{Handler: handler}), nil
}

func resolveLevel(env, raw string) (slog.Level, error) {
	if strings.TrimSpace(raw) != "" {
		return parseLevel(raw)
	}

	switch env {
	case "prod":
		return slog.LevelInfo, nil
	case "dev":
		return slog.LevelDebug, nil
	default:
		return 0, fmt.Errorf("unknown environment %q: expected dev or prod", env)
	}
}

func parseLevel(raw string) (slog.Level, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn", "warning":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return 0, fmt.Errorf("unknown log level %q: expected debug, info, warn or error", raw)
	}
}

// sensitiveKeys are redacted by attribute name, whoever logs them.
var sensitiveKeys = map[string]struct{}{
	"authorization": {},
	"api_key":       {},
	"bio":           {},
	"birth_date":    {},
	"body":          {},
	"chat_name":     {},
	"content":       {},
	"cookie":        {},
	"email":         {},
	"jwt":           {},
	"login":         {},
	"message":       {},
	"new_name":      {},
	"nickname":      {},
	"password":      {},
	"payload":       {},
	"phone":         {},
	"photo":         {},
	"photo_key":     {},
	"photo_url":     {},
	"refresh_token": {},
	"secret":        {},
	"session":       {},
	"session_id":    {},
	"text":          {},
	"token":         {},
	"user_name":     {},
	"username":      {},
	"access_token":  {},
}

var (
	// piiAssignments matches key=value and key: value pairs inside free-form
	// text such as error messages (including quoted values).
	piiAssignments = regexp.MustCompile(
		`(?i)\b(login|username|user_name|email|phone|text|chat_name|new_name|nickname|bio|birth_date|photo|photo_key|photo_url|password|token|secret|cookie|authorization|api_key|access_token|refresh_token)\s*[=:]\s*("[^"]*"|'[^']*'|\S+)`,
	)
	// piiPostgresDetail matches PostgreSQL detail messages like
	// "Key (login)=(alice) already exists".
	piiPostgresDetail = regexp.MustCompile(`(?i)\bkey\s*\([^)]*\)\s*=\s*\([^)]*\)`)
)

func replaceAttr(_ []string, attr slog.Attr) slog.Attr {
	key := strings.ToLower(attr.Key)
	if _, ok := sensitiveKeys[key]; ok {
		return slog.String(attr.Key, redacted)
	}

	switch key {
	case slog.MessageKey, "error":
		return slog.String(attr.Key, sanitize(valueString(attr.Value)))
	}

	return attr
}

// sanitize removes the most common PII shapes from free-form text. It is a
// best-effort safety net: callers must still avoid logging user data.
func sanitize(text string) string {
	text = piiPostgresDetail.ReplaceAllString(text, redacted)
	return piiAssignments.ReplaceAllString(text, redacted)
}

func valueString(v slog.Value) string {
	if v.Kind() == slog.KindString {
		return v.String()
	}

	if err, ok := v.Any().(error); ok {
		return err.Error()
	}

	return fmt.Sprint(v.Any())
}

func buildVersion() string {
	if Version != "" {
		return Version
	}

	if info, ok := debug.ReadBuildInfo(); ok {
		if version := info.Main.Version; version != "" && version != "(devel)" {
			return version
		}
	}

	return "dev"
}

func instanceName() string {
	if name := os.Getenv("INSTANCE_NAME"); name != "" {
		return name
	}

	hostname, err := os.Hostname()
	if err != nil || hostname == "" {
		return "unknown"
	}

	return hostname
}
