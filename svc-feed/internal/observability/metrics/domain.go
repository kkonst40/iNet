package metrics

import "github.com/prometheus/client_golang/prometheus"

var (
	feedPostsCreatedTotal = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "feed_posts_created_total",
		Help: "Total number of posts created.",
	})

	feedCommentsCreatedTotal = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "feed_comments_created_total",
		Help: "Total number of comments created.",
	})

	feedLikesTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "feed_likes_total",
		Help: "Total number of post like actions.",
	}, []string{"action"})

	feedFollowsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "feed_follows_total",
		Help: "Total number of follow/unfollow actions.",
	}, []string{"action"})
)

func init() {
	registry.MustRegister(
		feedPostsCreatedTotal,
		feedCommentsCreatedTotal,
		feedLikesTotal,
		feedFollowsTotal,
	)
}

// IncFeedPostCreated counts a created post.
func IncFeedPostCreated() {
	feedPostsCreatedTotal.Inc()
}

// IncFeedCommentCreated counts a created comment.
func IncFeedCommentCreated() {
	feedCommentsCreatedTotal.Inc()
}

// IncFeedLike counts a like action (like or unlike).
func IncFeedLike(action string) {
	feedLikesTotal.WithLabelValues(action).Inc()
}

// IncFeedFollow counts a follow action (follow or unfollow).
func IncFeedFollow(action string) {
	feedFollowsTotal.WithLabelValues(action).Inc()
}
