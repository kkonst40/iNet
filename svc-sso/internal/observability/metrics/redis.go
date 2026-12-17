package metrics

import (
	"context"
	"errors"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/redis/go-redis/v9"
)

var fastLatencyBuckets = []float64{
	0.001, 0.0025, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5,
}

var (
	redisCommandsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "redis_commands_total",
		Help: "Total number of Redis commands executed.",
	}, []string{"cmd"})

	redisCommandDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "redis_command_duration_seconds",
		Help:    "Redis command duration in seconds.",
		Buckets: fastLatencyBuckets,
	}, []string{"cmd"})

	redisErrorsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "redis_errors_total",
		Help: "Total number of Redis command errors (excluding redis.Nil).",
	}, []string{"cmd"})
)

func init() {
	registry.MustRegister(redisCommandsTotal, redisCommandDuration, redisErrorsTotal)
}

// NewRedisHook returns a go-redis hook that records command count, duration
// and error metrics.
func NewRedisHook() redis.Hook {
	return redisHook{}
}

type redisHook struct{}

func (redisHook) DialHook(next redis.DialHook) redis.DialHook {
	return next
}

func (redisHook) ProcessHook(next redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, cmd redis.Cmder) error {
		start := time.Now()
		err := next(ctx, cmd)
		observeRedisCommand(cmd.Name(), err, time.Since(start))

		return err
	}
}

func (redisHook) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return func(ctx context.Context, cmds []redis.Cmder) error {
		start := time.Now()
		err := next(ctx, cmds)
		elapsed := time.Since(start)

		for _, cmd := range cmds {
			cmdErr := err
			if cmdErr == nil {
				cmdErr = cmd.Err()
			}
			observeRedisCommand(cmd.Name(), cmdErr, elapsed)
		}

		return err
	}
}

func observeRedisCommand(cmd string, err error, duration time.Duration) {
	redisCommandsTotal.WithLabelValues(cmd).Inc()
	redisCommandDuration.WithLabelValues(cmd).Observe(duration.Seconds())

	if err != nil && !errors.Is(err, redis.Nil) {
		redisErrorsTotal.WithLabelValues(cmd).Inc()
	}
}
