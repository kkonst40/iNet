package ratelimiter

import (
	"hash/fnv"
	"sync"
	"time"

	"github.com/kkonst40/svc-profile/internal/config"
	"golang.org/x/time/rate"
)

const shardCount = 64

type client struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

type shard struct {
	mu  sync.Mutex
	ips map[string]*client
}

type IPRateLimiter struct {
	shards   []*shard
	limit    rate.Limit
	maxBurst int
	stop     chan struct{}
	stopOnce sync.Once
}

func New(cfg *config.Config) *IPRateLimiter {
	limiter := &IPRateLimiter{
		shards:   make([]*shard, shardCount),
		limit:    rate.Limit(cfg.RateLimiter.Limit),
		maxBurst: cfg.RateLimiter.MaxBurst,
		stop:     make(chan struct{}),
	}

	cleanupInterval := time.Duration(cfg.RateLimiter.CleanupIntervalSeconds) * time.Second
	ipIdleLifetime := time.Duration(cfg.RateLimiter.IPIdleLifetimeSeconds) * time.Second

	for i := range limiter.shards {
		limiter.shards[i] = &shard{ips: make(map[string]*client)}
		go limiter.cleanupVisitors(i, cleanupInterval, ipIdleLifetime)
	}

	return limiter
}

func (l *IPRateLimiter) Limit() float64 {
	return float64(l.limit)
}

func (l *IPRateLimiter) Stop() {
	l.stopOnce.Do(func() {
		close(l.stop)
	})
}

func (l *IPRateLimiter) GetLimiter(ip string) *rate.Limiter {
	shard := l.getShard(ip)

	shard.mu.Lock()
	defer shard.mu.Unlock()

	v, exists := shard.ips[ip]
	if !exists {
		limiter := rate.NewLimiter(l.limit, l.maxBurst)
		shard.ips[ip] = &client{limiter, time.Now()}
		return limiter
	}

	v.lastSeen = time.Now()
	return v.limiter
}

func (l *IPRateLimiter) cleanupVisitors(shardIndex int, d, ipIdleLifetime time.Duration) {
	shard := l.shards[shardIndex]
	ticker := time.NewTicker(d)
	defer ticker.Stop()

	for {
		select {
		case <-l.stop:
			return
		case <-ticker.C:
			shard.mu.Lock()
			for ip, v := range shard.ips {
				if time.Since(v.lastSeen) > ipIdleLifetime {
					delete(shard.ips, ip)
				}
			}
			shard.mu.Unlock()
		}
	}
}

func (l *IPRateLimiter) getShard(ip string) *shard {
	h := fnv.New32a()
	h.Write([]byte(ip))
	return l.shards[h.Sum32()%shardCount]
}
