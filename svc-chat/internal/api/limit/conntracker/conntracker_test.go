package conntracker

import (
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
	"uuid"
)

func TestAcquireReleaseAndMaxPerUser(t *testing.T) {
	tracker := New(2)
	userID := uuid.New()

	require.True(t, tracker.Acquire(userID), "first acquisition failed")
	require.True(t, tracker.Acquire(userID), "second acquisition failed")
	require.False(t, tracker.Acquire(userID), "acquisition above max must fail")

	tracker.Release(userID)
	require.True(t, tracker.Acquire(userID), "acquisition after release must succeed")
}

func TestAcquireIsPerUser(t *testing.T) {
	tracker := New(1)
	first := uuid.New()
	second := uuid.New()

	require.True(t, tracker.Acquire(first), "first user acquisition failed")
	require.False(t, tracker.Acquire(first), "second acquisition for the same user succeeded")
	require.True(t, tracker.Acquire(second), "different user was blocked")
}

func TestReleaseWithoutAcquireDoesNotUnderflow(t *testing.T) {
	tracker := New(1)
	userID := uuid.New()

	tracker.Release(userID)
	require.True(t, tracker.Acquire(userID), "tracker is stuck after release without acquire")
}

func TestAcquireConcurrentRespectsLimit(t *testing.T) {
	const (
		maxPerUser = 10
		goroutines = 100
	)
	tracker := New(maxPerUser)
	userID := uuid.New()

	var acquired atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if tracker.Acquire(userID) {
				acquired.Add(1)
			}
		}()
	}
	wg.Wait()

	require.Equal(t, int64(maxPerUser), acquired.Load())

	for i := 0; i < maxPerUser; i++ {
		tracker.Release(userID)
	}
	require.True(t, tracker.Acquire(userID), "acquisition after concurrent releases failed")
}
