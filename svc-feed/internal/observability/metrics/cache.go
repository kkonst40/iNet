package metrics

import "github.com/prometheus/client_golang/prometheus"

var (
	userInfoCacheLookups = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "user_info_cache_lookups_total",
		Help: "Total number of user info cache entry lookups.",
	}, []string{"result"})

	userInfoCacheUpdates = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "user_info_cache_updates_total",
		Help: "Total number of user info cache update operations.",
	}, []string{"result"})
)

func init() {
	registry.MustRegister(userInfoCacheLookups, userInfoCacheUpdates)
}

// AddUserInfoCacheHits counts hit cache entries.
func AddUserInfoCacheHits(n int) {
	if n > 0 {
		userInfoCacheLookups.WithLabelValues("hit").Add(float64(n))
	}
}

// AddUserInfoCacheMisses counts missed cache entries.
func AddUserInfoCacheMisses(n int) {
	if n > 0 {
		userInfoCacheLookups.WithLabelValues("miss").Add(float64(n))
	}
}

// IncUserInfoCacheLookupError counts a failed cache lookup operation.
func IncUserInfoCacheLookupError() {
	userInfoCacheLookups.WithLabelValues("error").Inc()
}

// IncUserInfoCacheUpdate counts a cache update operation outcome.
func IncUserInfoCacheUpdate(result string) {
	userInfoCacheUpdates.WithLabelValues(result).Inc()
}
