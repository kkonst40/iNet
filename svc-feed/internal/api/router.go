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
	rateLimiter *ratelimiter.IPRateLimiter,
	cfg *config.Config,
) http.Handler {
	router := http.NewServeMux()

	router.HandleFunc("GET /feed", feedHandler.GetFeed)

	router.HandleFunc("POST /posts", postHandler.Create)
	router.HandleFunc("GET /posts/{postId}", postHandler.Get)
	router.HandleFunc("DELETE /posts/{postId}", postHandler.Delete)
	router.HandleFunc("GET /users/{userId}/posts", postHandler.GetByAuthor)

	router.HandleFunc("POST /posts/{postId}/likes", likeHandler.Like)
	router.HandleFunc("DELETE /posts/{postId}/likes", likeHandler.Unlike)

	router.HandleFunc("GET /posts/{postId}/comments", commentHandler.GetTree)
	router.HandleFunc("POST /posts/{postId}/comments", commentHandler.Create)
	router.HandleFunc("DELETE /comments/{commentId}", commentHandler.Delete)

	router.HandleFunc("PUT /users/{userId}/subscription", subscriptionHandler.Follow)
	router.HandleFunc("DELETE /users/{userId}/subscription", subscriptionHandler.Unfollow)
	router.HandleFunc("GET /users/{userId}/followers", subscriptionHandler.GetFollowers)
	router.HandleFunc("GET /users/{userId}/following", subscriptionHandler.GetFollowing)

	router.HandleFunc("GET /users/by-login", profileHandler.GetByLogin)
	router.HandleFunc("GET /users/{userId}", profileHandler.GetByID)

	httpStack := middleware.CreateStack(
		middleware.Logger,
		middleware.Recovery,
		middleware.Metrics,
		middleware.LimitRate(rateLimiter),
		middleware.Timeout(time.Duration(cfg.RequestTimeoutSeconds)*time.Second),
		middleware.Auth(tokenValidator),
	)

	mainRouter := http.NewServeMux()
	mainRouter.Handle("/", httpStack(router))

	return mainRouter
}
