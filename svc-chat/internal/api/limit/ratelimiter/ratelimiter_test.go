package ratelimiter

import (
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kkonst40/svc-chat/internal/config"
)

func newTestLimiter(t *testing.T, limit, burst int) *IPRateLimiter {
	t.Helper()

	limiter := New(&config.Config{
		RateLimiter: config.RateLimiterConfig{
			Limit:                  limit,
			MaxBurst:               burst,
			CleanupIntervalSeconds: 3600,
			IPIdleLifetimeSeconds:  3600,
		},
	})
	t.Cleanup(limiter.Stop)

	return limiter
}

func TestGetLimiter_AllowBurstAndDeny(t *testing.T) {
	limiter := newTestLimiter(t, 1, 3)
	ipLimiter := limiter.GetLimiter("192.0.2.10")

	for i := 0; i < 3; i++ {
		require.True(t, ipLimiter.Allow(), "request %d was denied within burst", i)
	}
	require.False(t, ipLimiter.Allow(), "request above burst was allowed")
}

func TestGetLimiter_ReturnsSameLimiterForIP(t *testing.T) {
	limiter := newTestLimiter(t, 10, 10)

	first := limiter.GetLimiter("192.0.2.10")
	second := limiter.GetLimiter("192.0.2.10")
	require.Same(t, first, second)

	other := limiter.GetLimiter("192.0.2.11")
	require.NotSame(t, first, other)
}

func TestLimit(t *testing.T) {
	limiter := newTestLimiter(t, 25, 25)
	require.EqualValues(t, 25, limiter.Limit())
}

func TestGetLimiter_Concurrent(t *testing.T) {
	limiter := newTestLimiter(t, 1000, 1000)

	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()

			ip := "192.0.2.10"
			if index%2 == 0 {
				ip = "192.0.2.11"
			}
			_ = limiter.GetLimiter(ip).Allow()
		}(i)
	}
	wg.Wait()
}

func TestCleanupVisitors(t *testing.T) {
	limiter := newTestLimiter(t, 10, 10)
	ip := "192.0.2.10"
	_ = limiter.GetLimiter(ip)

	shard := limiter.getShard(ip)
	shardIndex := -1
	for i, candidate := range limiter.shards {
		if candidate == shard {
			shardIndex = i
			break
		}
	}
	require.NotEqual(t, -1, shardIndex, "shard not found")

	go limiter.cleanupVisitors(shardIndex, 5*time.Millisecond, time.Millisecond)

	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	timeout := time.NewTimer(2 * time.Second)
	defer timeout.Stop()

	for {
		shard.mu.Lock()
		_, exists := shard.ips[ip]
		shard.mu.Unlock()
		if !exists {
			return
		}

		select {
		case <-ticker.C:
		case <-timeout.C:
			require.Fail(t, "idle limiter was not cleaned up")
		}
	}
}

func TestStop_IsIdempotent(t *testing.T) {
	limiter := newTestLimiter(t, 10, 10)
	limiter.Stop()
	limiter.Stop()
}
