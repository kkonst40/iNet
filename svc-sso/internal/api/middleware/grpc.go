package middleware

import (
	"context"
	"fmt"
	"log/slog"
	"runtime/debug"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// GRPCUnaryLogger logs every unary gRPC call and converts panics into
// codes.Internal so a single handler cannot crash the process.
func GRPCUnaryLogger() grpc.UnaryServerInterceptor {
	return func(
		ctx context.Context,
		req any,
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (resp any, err error) {
		start := time.Now()

		defer func() {
			if recovered := recover(); recovered != nil {
				slog.ErrorContext(
					ctx,
					"grpc_panic_recovered",
					"method", info.FullMethod,
					"error", fmt.Sprint(recovered),
					"stack", string(debug.Stack()),
				)

				resp = nil
				err = status.Error(codes.Internal, "internal error")
			}

			code := status.Code(err)
			level := grpcLogLevel(code)

			attrs := []slog.Attr{
				slog.String("method", info.FullMethod),
				slog.String("code", code.String()),
				slog.Float64("duration_ms", float64(time.Since(start).Microseconds())/1000),
			}
			if level >= slog.LevelError && err != nil {
				attrs = append(attrs, slog.String("error", err.Error()))
			}

			slog.LogAttrs(ctx, level, "grpc_request", attrs...)
		}()

		return handler(ctx, req)
	}
}

func grpcLogLevel(code codes.Code) slog.Level {
	switch code {
	case codes.OK,
		codes.Canceled,
		codes.InvalidArgument,
		codes.NotFound,
		codes.AlreadyExists,
		codes.PermissionDenied,
		codes.FailedPrecondition,
		codes.OutOfRange,
		codes.Unimplemented,
		codes.Unauthenticated:
		return slog.LevelInfo
	case codes.ResourceExhausted:
		return slog.LevelWarn
	default:
		return slog.LevelError
	}
}
