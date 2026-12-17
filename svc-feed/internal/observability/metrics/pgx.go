package metrics

import (
	"sync"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
)

var (
	pgxPoolMu sync.RWMutex
	pgxPool   *pgxpool.Pool

	pgxPoolAcquiredConnsDesc = prometheus.NewDesc(
		"pgxpool_acquired_conns",
		"Number of pool connections currently acquired.",
		nil, nil,
	)
	pgxPoolIdleConnsDesc = prometheus.NewDesc(
		"pgxpool_idle_conns",
		"Number of idle pool connections.",
		nil, nil,
	)
	pgxPoolMaxConnsDesc = prometheus.NewDesc(
		"pgxpool_max_conns",
		"Maximum number of connections allowed in the pool.",
		nil, nil,
	)
	pgxPoolTotalConnsDesc = prometheus.NewDesc(
		"pgxpool_total_conns",
		"Total number of connections in the pool.",
		nil, nil,
	)
	pgxPoolAcquireDurationDesc = prometheus.NewDesc(
		"pgxpool_acquire_duration_seconds_total",
		"Total time spent acquiring connections from the pool, in seconds.",
		nil, nil,
	)
	pgxPoolEmptyAcquireDesc = prometheus.NewDesc(
		"pgxpool_empty_acquire_total",
		"Total number of acquires that had to wait because the pool was empty.",
		nil, nil,
	)
	pgxPoolCanceledAcquireDesc = prometheus.NewDesc(
		"pgxpool_canceled_acquire_total",
		"Total number of canceled connection acquires.",
		nil, nil,
	)
	pgxPoolNewConnsDesc = prometheus.NewDesc(
		"pgxpool_new_conns_total",
		"Total number of new connections created by the pool.",
		nil, nil,
	)
)

type pgxPoolCollector struct{}

func (pgxPoolCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- pgxPoolAcquiredConnsDesc
	ch <- pgxPoolIdleConnsDesc
	ch <- pgxPoolMaxConnsDesc
	ch <- pgxPoolTotalConnsDesc
	ch <- pgxPoolAcquireDurationDesc
	ch <- pgxPoolEmptyAcquireDesc
	ch <- pgxPoolCanceledAcquireDesc
	ch <- pgxPoolNewConnsDesc
}

func (pgxPoolCollector) Collect(ch chan<- prometheus.Metric) {
	pgxPoolMu.RLock()
	pool := pgxPool
	pgxPoolMu.RUnlock()

	if pool == nil {
		return
	}

	stat := pool.Stat()

	ch <- prometheus.MustNewConstMetric(pgxPoolAcquiredConnsDesc, prometheus.GaugeValue, float64(stat.AcquiredConns()))
	ch <- prometheus.MustNewConstMetric(pgxPoolIdleConnsDesc, prometheus.GaugeValue, float64(stat.IdleConns()))
	ch <- prometheus.MustNewConstMetric(pgxPoolMaxConnsDesc, prometheus.GaugeValue, float64(stat.MaxConns()))
	ch <- prometheus.MustNewConstMetric(pgxPoolTotalConnsDesc, prometheus.GaugeValue, float64(stat.TotalConns()))
	ch <- prometheus.MustNewConstMetric(pgxPoolAcquireDurationDesc, prometheus.CounterValue, stat.AcquireDuration().Seconds())
	ch <- prometheus.MustNewConstMetric(pgxPoolEmptyAcquireDesc, prometheus.CounterValue, float64(stat.EmptyAcquireCount()))
	ch <- prometheus.MustNewConstMetric(pgxPoolCanceledAcquireDesc, prometheus.CounterValue, float64(stat.CanceledAcquireCount()))
	ch <- prometheus.MustNewConstMetric(pgxPoolNewConnsDesc, prometheus.CounterValue, float64(stat.NewConnsCount()))
}

// RegisterDBPool attaches the pgx pool collector to the given pool. It is safe
// to call again; the collector always reports the latest registered pool.
func RegisterDBPool(pool *pgxpool.Pool) {
	pgxPoolMu.Lock()
	pgxPool = pool
	pgxPoolMu.Unlock()
}

func init() {
	registry.MustRegister(pgxPoolCollector{})
}
