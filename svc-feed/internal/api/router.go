package api

import (
	"net/http"
	"time"

	commenthandler "github.com/kkonst40/svc-feed/internal/api/handler/comment"
	feedhandler "github.com/kkonst40/svc-feed/internal/api/handler/feed"
	likehandler "github.com/kkonst40/svc-feed/internal/api/handler/like"
	posthandler "github.com/kkonst40/svc-feed/internal/api/handler/post"
	profilehandler "github.com/kkonst40/svc-feed/internal/api/handler/profile"
	subscriptionhandler "github.com/kkonst40/svc-feed/internal/api/handler/subscription"
	"github.com/kkonst40/svc-feed/internal/api/limit/ratelimiter"
	"github.com/kkonst40/svc-feed/internal/api/middleware"
	"github.com/kkonst40/svc-feed/internal/config"
	"github.com/kkonst40/svc-feed/internal/service/auth"
)

func NewRouter(
	feedHandler *feedhandler.Handler,
	postHandler *posthandler.Handler,
	likeHandler *likehandler.Handler,
	commentHandler *commenthandler.Handler,
	subscriptionHandler *subscriptionhandler.Handler,
	profileHandler *profilehandler.Handler,
	tokenValidator *auth.TokenValidator,
	rateLimiter ratelimiter.Limiter,
	cfg *config.Config,
) http.Handler {
	router := http.NewServeMux()

	readRule := ratelimiter.Rule{
		Class: "read",
		Rate:  float64(cfg.RateLimiter.Read.RPS),
		Burst: cfg.RateLimiter.Read.Burst,
	}
	writeRule := ratelimiter.Rule{
		Class: "write",
		Rate:  float64(cfg.RateLimiter.Write.RPS),
		Burst: cfg.RateLimiter.Write.Burst,
	}
	contentRule := ratelimiter.Rule{
		Class: "content",
		Rate:  float64(cfg.RateLimiter.Content.RPS),
		Burst: cfg.RateLimiter.Content.Burst,
	}

	handle := func(pattern string, rule ratelimiter.Rule, handler http.Handler) {
		router.Handle(pattern, middleware.LimitUser(rateLimiter, rule)(handler))
	}

	handle("GET /feed", readRule, http.HandlerFunc(feedHandler.GetFeed))

	handle("POST /posts", contentRule, http.HandlerFunc(postHandler.Create))
	handle("GET /posts/{postId}", readRule, http.HandlerFunc(postHandler.Get))
	handle("DELETE /posts/{postId}", writeRule, http.HandlerFunc(postHandler.Delete))
	handle("GET /users/{userId}/posts", readRule, http.HandlerFunc(postHandler.GetByAuthor))

	handle("POST /posts/{postId}/likes", writeRule, http.HandlerFunc(likeHandler.Like))
	handle("DELETE /posts/{postId}/likes", writeRule, http.HandlerFunc(likeHandler.Unlike))

	handle("GET /posts/{postId}/comments", readRule, http.HandlerFunc(commentHandler.GetTree))
	handle("POST /posts/{postId}/comments", contentRule, http.HandlerFunc(commentHandler.Create))
	handle("DELETE /comments/{commentId}", writeRule, http.HandlerFunc(commentHandler.Delete))

	handle("PUT /users/{userId}/subscription", writeRule, http.HandlerFunc(subscriptionHandler.Follow))
	handle("DELETE /users/{userId}/subscription", writeRule, http.HandlerFunc(subscriptionHandler.Unfollow))
	handle("GET /users/{userId}/followers", readRule, http.HandlerFunc(subscriptionHandler.GetFollowers))
	handle("GET /users/{userId}/following", readRule, http.HandlerFunc(subscriptionHandler.GetFollowing))

	handle("GET /users/by-login", readRule, http.HandlerFunc(profileHandler.GetByLogin))
	handle("GET /users/{userId}", readRule, http.HandlerFunc(profileHandler.GetByID))

	httpStack := middleware.CreateStack(
		middleware.Logger,
		middleware.Recovery,
		middleware.Metrics,
		middleware.Timeout(time.Duration(cfg.RequestTimeoutSeconds)*time.Second),
		middleware.Auth(tokenValidator),
	)

	mainRouter := http.NewServeMux()
	mainRouter.Handle("/", httpStack(router))

	return mainRouter
}
