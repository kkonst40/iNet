package middleware

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestGRPCUnaryLoggerLogsSuccessfulCall(t *testing.T) {
	buf := captureDefaultLogger(t)
	interceptor := GRPCUnaryLogger()
	info := &grpc.UnaryServerInfo{FullMethod: "/user.UserService/Exist"}

	resp, err := interceptor(
		context.Background(),
		nil,
		info,
		func(context.Context, any) (any, error) {
			return "ok", nil
		},
	)
	require.NoError(t, err)
	require.Equal(t, "ok", resp)

	entries := decodeLogEntries(t, buf)
	require.Len(t, entries, 1)

	entry := entries[0]
	require.Equal(t, "grpc_request", entry["msg"])
	require.Equal(t, "INFO", entry["level"])
	require.Equal(t, info.FullMethod, entry["method"])
	require.Equal(t, "OK", entry["code"])
	require.Nil(t, entry["error"])
}

func TestGRPCUnaryLoggerLogsClientErrorAtInfoLevel(t *testing.T) {
	buf := captureDefaultLogger(t)
	interceptor := GRPCUnaryLogger()
	info := &grpc.UnaryServerInfo{FullMethod: "/user.UserService/Exist"}

	_, err := interceptor(
		context.Background(),
		nil,
		info,
		func(context.Context, any) (any, error) {
			return nil, status.Error(codes.InvalidArgument, "bad request")
		},
	)
	require.Error(t, err)

	entries := decodeLogEntries(t, buf)
	require.Len(t, entries, 1)
	require.Equal(t, "INFO", entries[0]["level"])
	require.Equal(t, "InvalidArgument", entries[0]["code"])
	require.Nil(t, entries[0]["error"])
}

func TestGRPCUnaryLoggerLogsInternalError(t *testing.T) {
	buf := captureDefaultLogger(t)
	interceptor := GRPCUnaryLogger()
	info := &grpc.UnaryServerInfo{FullMethod: "/user.UserService/Exist"}

	_, err := interceptor(
		context.Background(),
		nil,
		info,
		func(context.Context, any) (any, error) {
			return nil, status.Error(codes.Internal, "storage failed")
		},
	)
	require.Error(t, err)

	entries := decodeLogEntries(t, buf)
	require.Len(t, entries, 1)
	require.Equal(t, "ERROR", entries[0]["level"])
	require.Equal(t, "Internal", entries[0]["code"])
	require.Contains(t, entries[0]["error"], "storage failed")
}

func TestGRPCUnaryLoggerRecoversPanic(t *testing.T) {
	buf := captureDefaultLogger(t)
	interceptor := GRPCUnaryLogger()
	info := &grpc.UnaryServerInfo{FullMethod: "/user.UserService/Exist"}

	resp, err := interceptor(
		context.Background(),
		nil,
		info,
		func(context.Context, any) (any, error) {
			panic("boom")
		},
	)
	require.Nil(t, resp)
	require.Error(t, err)
	require.Equal(t, codes.Internal, status.Code(err))

	entries := decodeLogEntries(t, buf)
	require.Len(t, entries, 2)

	panicEntry := entries[0]
	require.Equal(t, "grpc_panic_recovered", panicEntry["msg"])
	require.Equal(t, info.FullMethod, panicEntry["method"])
	require.Equal(t, "boom", panicEntry["error"])
	require.NotEmpty(t, panicEntry["stack"])

	requestEntry := entries[1]
	require.Equal(t, "grpc_request", requestEntry["msg"])
	require.Equal(t, "ERROR", requestEntry["level"])
	require.Equal(t, "Internal", requestEntry["code"])
}
