package ratelimiter

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRedisLimiterValidation(t *testing.T) {
	limiter := NewRedis(nil, "test:")

	_, err := limiter.Allow(context.Background(), "user", "subject", Rule{Class: "read", Rate: 1, Burst: 1})
	require.Error(t, err)

	limiter = NewRedis(nil, "test:")
	_, err = limiter.Allow(context.Background(), "", "", Rule{})
	require.Error(t, err)
}

func TestRuleRequiresPositiveRateAndBurst(t *testing.T) {
	limiter := &RedisLimiter{}
	for _, rule := range []Rule{
		{Class: "", Rate: 1, Burst: 1},
		{Class: "read", Rate: 0, Burst: 1},
		{Class: "read", Rate: 1, Burst: 0},
	} {
		_, err := limiter.Allow(context.Background(), "user", "subject", rule)
		require.Error(t, err)
	}
}
