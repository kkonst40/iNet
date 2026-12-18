package requestinfo_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"uuid"

	"github.com/stretchr/testify/require"

	"github.com/kkonst40/svc-chat/internal/api/requestinfo"
	"github.com/kkonst40/svc-chat/internal/testutil"
)

func TestInfo_RequestID(t *testing.T) {
	info := requestinfo.New(testutil.ChatID)
	require.Equal(t, testutil.ChatID.String(), info.RequestID())
}

func TestInfo_UserID(t *testing.T) {
	info := requestinfo.New(testutil.ChatID)

	info.SetUserID(uuid.Nil())
	require.Empty(t, info.UserID())

	info.SetUserID(testutil.UserID)
	require.Equal(t, testutil.UserID.String(), info.UserID())
}

func TestInfo_Error(t *testing.T) {
	info := requestinfo.New(testutil.ChatID)
	wantErr := errors.New("boom")

	info.SetError("forbidden", wantErr)

	kind, err := info.Error()
	require.Equal(t, "forbidden", kind)
	require.ErrorIs(t, err, wantErr)
}

func TestInfo_RateLimit(t *testing.T) {
	info := requestinfo.New(testutil.ChatID)

	_, _, _, _, ok := info.RateLimit()
	require.False(t, ok, "rate limit should be unset initially")

	info.SetRateLimit("user", "read", "192.0.2.10", 25)

	scope, class, ip, limit, ok := info.RateLimit()
	require.True(t, ok)
	require.Equal(t, "user", scope)
	require.Equal(t, "read", class)
	require.Equal(t, "192.0.2.10", ip)
	require.Equal(t, 25.0, limit)
}

func TestInfo_Context(t *testing.T) {
	info := requestinfo.New(testutil.ChatID)
	ctx := requestinfo.WithContext(context.Background(), info)

	require.Same(t, info, requestinfo.FromContext(ctx))
	require.Nil(t, requestinfo.FromContext(context.Background()))
}

func TestInfo_ConcurrentAccess(t *testing.T) {
	info := requestinfo.New(testutil.ChatID)

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()

			info.SetUserID(uuid.New())
			info.SetError("internal", errors.New("boom"))
			info.SetRateLimit("user", "read", "192.0.2.10", float64(index))
			_, _ = info.Error()
			_ = info.UserID()
			_, _, _, _, _ = info.RateLimit()
			_ = info.RequestID()
		}(i)
	}
	wg.Wait()
}
