package api

import (
	"net/http"
	"time"

	profilehandler "github.com/kkonst40/svc-profile/internal/api/handler/profile"
	"github.com/kkonst40/svc-profile/internal/api/limit/ratelimiter"
	"github.com/kkonst40/svc-profile/internal/api/middleware"
	"github.com/kkonst40/svc-profile/internal/config"
	"github.com/kkonst40/svc-profile/internal/service/auth"
)

func NewRouter(
	profileHandler *profilehandler.Handler,
	tokenValidator *auth.TokenValidator,
	rateLimiter *ratelimiter.IPRateLimiter,
	cfg *config.Config,
) http.Handler {
	httpStack := middleware.CreateStack(
		middleware.Logger,
		middleware.Recovery,
		middleware.Metrics,
		middleware.LimitRate(rateLimiter),
		middleware.Timeout(time.Duration(cfg.RequestTimeoutSeconds)*time.Second),
		middleware.Auth(tokenValidator),
	)

	// Avatars themselves are public (the MinIO bucket is public), so the
	// redirect endpoint can be used directly in <img> tags.
	publicStack := middleware.CreateStack(
		middleware.Logger,
		middleware.Recovery,
		middleware.Metrics,
		middleware.LimitRate(rateLimiter),
		middleware.Timeout(time.Duration(cfg.RequestTimeoutSeconds)*time.Second),
	)

	router := http.NewServeMux()

	// The middleware stack is applied per route: the mux sets r.Pattern
	// before calling the handler, so access logs contain the matched route.
	router.Handle("GET /me", httpStack(http.HandlerFunc(profileHandler.GetMe)))
	router.Handle("PUT /me", httpStack(http.HandlerFunc(profileHandler.UpdateMe)))
	router.Handle("POST /me/photo", httpStack(http.HandlerFunc(profileHandler.UploadPhoto)))
	router.Handle("DELETE /me/photo", httpStack(http.HandlerFunc(profileHandler.DeletePhoto)))

	router.Handle("GET /avatars", httpStack(http.HandlerFunc(profileHandler.GetAvatars)))
	router.Handle("GET /profiles/by-login", httpStack(http.HandlerFunc(profileHandler.GetByLogin)))
	router.Handle("GET /profiles/{userId}", httpStack(http.HandlerFunc(profileHandler.GetByID)))
	router.Handle(
		"GET /profiles/{userId}/avatar",
		publicStack(http.HandlerFunc(profileHandler.GetAvatar)),
	)

	return router
}
