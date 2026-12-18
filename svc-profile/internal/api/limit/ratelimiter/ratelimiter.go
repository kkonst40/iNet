// Package ratelimiter implements a Redis-backed token-bucket rate limiter.
package ratelimiter

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// Rule describes one token bucket. Class is used in Redis keys and metric
// labels, Rate is the number of tokens added per second and Burst is the
// bucket capacity.
type Rule struct {
	Class string
	Rate  float64
	Burst int
}

// Decision is the result of one token-bucket check.
type Decision struct {
	Allowed    bool
	Limit      int
	Remaining  int
	RetryAfter time.Duration
	Reset      time.Duration
}

// Limiter checks a request against a rule for a scope/subject pair.
type Limiter interface {
	Allow(ctx context.Context, scope, subject string, rule Rule) (Decision, error)
}

// RedisLimiter keeps token buckets in Redis. The script is atomic, so all
// replicas of a service share the same quotas.
type RedisLimiter struct {
	client *redis.Client
	prefix string
}

func NewRedis(client *redis.Client, prefix string) *RedisLimiter {
	return &RedisLimiter{
		client: client,
		prefix: prefix,
	}
}

var tokenBucketScript = redis.NewScript(`
local capacity = tonumber(ARGV[1])
local ratePerMilli = tonumber(ARGV[2])
local ttlMillis = tonumber(ARGV[3])
local now = tonumber(ARGV[4])

local data = redis.call('HMGET', KEYS[1], 'tokens', 'ts')
local tokens = tonumber(data[1])
local last = tonumber(data[2])
if tokens == nil or last == nil then
  tokens = capacity
  last = now
end

local elapsed = now - last
if elapsed < 0 then
  elapsed = 0
end
tokens = math.min(capacity, tokens + elapsed * ratePerMilli)

local allowed = 0
if tokens >= 1 then
  allowed = 1
  tokens = tokens - 1
end

local remaining = math.floor(tokens)
if remaining < 0 then
  remaining = 0
end

local retryMillis = 0
if allowed == 0 then
  retryMillis = math.ceil((1 - tokens) / ratePerMilli)
  if retryMillis < 1 then
    retryMillis = 1
  end
end

local resetMillis = 0
if tokens < capacity then
  resetMillis = math.ceil((capacity - tokens) / ratePerMilli)
  if resetMillis < 1 then
    resetMillis = 1
  end
end

redis.call('HSET', KEYS[1], 'tokens', string.format('%.6f', tokens), 'ts', now)
redis.call('PEXPIRE', KEYS[1], ttlMillis)

return {allowed, capacity, remaining, resetMillis, retryMillis}
`)

// Allow consumes one token from the bucket for scope/class/subject.
func (l *RedisLimiter) Allow(ctx context.Context, scope, subject string, rule Rule) (Decision, error) {
	if l == nil || l.client == nil {
		return Decision{}, fmt.Errorf("rate limiter redis client is not configured")
	}
	if scope == "" || subject == "" {
		return Decision{}, fmt.Errorf("rate limiter scope and subject are required")
	}
	if rule.Class == "" || rule.Rate <= 0 || rule.Burst <= 0 {
		return Decision{}, fmt.Errorf("invalid rate limit rule %q", rule.Class)
	}

	now := time.Now().UnixMilli()
	ttlMillis := int64(math.Ceil(float64(rule.Burst)/rule.Rate*1000)) + 1000
	if ttlMillis < 1000 {
		ttlMillis = 1000
	}

	key := l.prefix + scope + ":" + rule.Class + ":" + subject
	raw, err := tokenBucketScript.Run(
		ctx,
		l.client,
		[]string{key},
		rule.Burst,
		strconv.FormatFloat(rule.Rate/1000, 'f', -1, 64),
		ttlMillis,
		now,
	).Int64Slice()
	if err != nil {
		return Decision{}, fmt.Errorf("rate limiter script: %w", err)
	}
	if len(raw) != 5 {
		return Decision{}, fmt.Errorf("unexpected rate limiter reply length: %d", len(raw))
	}

	return Decision{
		Allowed:    raw[0] == 1,
		Limit:      int(raw[1]),
		Remaining:  int(raw[2]),
		Reset:      time.Duration(raw[3]) * time.Millisecond,
		RetryAfter: time.Duration(raw[4]) * time.Millisecond,
	}, nil
}
