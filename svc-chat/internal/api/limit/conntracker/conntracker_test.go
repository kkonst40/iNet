package conntracker

import (
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAcquireReleaseAndMaxPerIP(t *testing.T) {
	tracker := New(2)
	ip := "192.0.2.10"

	require.True(t, tracker.Acquire(ip), "first acquisition failed")
	require.True(t, tracker.Acquire(ip), "second acquisition failed")
	require.False(t, tracker.Acquire(ip), "acquisition above max must fail")

	tracker.Release(ip)
	require.True(t, tracker.Acquire(ip), "acquisition after release must succeed")
}

func TestAcquireIsPerIP(t *testing.T) {
	tracker := New(1)

	require.True(t, tracker.Acquire("192.0.2.10"), "first IP acquisition failed")
	require.False(t, tracker.Acquire("192.0.2.10"), "second acquisition for the same IP succeeded")
	require.True(t, tracker.Acquire("192.0.2.11"), "different IP was blocked")
}

func TestReleaseWithoutAcquireDoesNotUnderflow(t *testing.T) {
	tracker := New(1)
	ip := "192.0.2.10"

	tracker.Release(ip)
	require.True(t, tracker.Acquire(ip), "tracker is stuck after release without acquire")
}

func TestAcquireConcurrentRespectsLimit(t *testing.T) {
	const (
		maxPerIP   = 10
		goroutines = 100
	)
	tracker := New(maxPerIP)
	ip := "192.0.2.10"

	var acquired atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if tracker.Acquire(ip) {
				acquired.Add(1)
			}
		}()
	}
	wg.Wait()

	require.Equal(t, int64(maxPerIP), acquired.Load())

	for i := 0; i < maxPerIP; i++ {
		tracker.Release(ip)
	}
	require.True(t, tracker.Acquire(ip), "acquisition after concurrent releases failed")
}
