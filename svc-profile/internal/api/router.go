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
	rateLimiter ratelimiter.Limiter,
	cfg *config.Config,
) http.Handler {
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
	heavyRule := ratelimiter.Rule{
		Class: "heavy",
		Rate:  float64(cfg.RateLimiter.Heavy.RPS),
		Burst: cfg.RateLimiter.Heavy.Burst,
	}
	publicReadRule := ratelimiter.Rule{
		Class: "public_read",
		Rate:  float64(cfg.RateLimiter.PublicRead.RPS),
		Burst: cfg.RateLimiter.PublicRead.Burst,
	}

	httpStack := middleware.CreateStack(
		middleware.Logger,
		middleware.Recovery,
		middleware.Metrics,
		middleware.Timeout(time.Duration(cfg.RequestTimeoutSeconds)*time.Second),
		middleware.Auth(tokenValidator),
	)

	// Avatars themselves are public (the MinIO bucket is public), so the
	// redirect endpoint can be used directly in <img> tags. It is rate limited
	// per IP instead of per user.
	publicStack := middleware.CreateStack(
		middleware.Logger,
		middleware.Recovery,
		middleware.Metrics,
		middleware.Timeout(time.Duration(cfg.RequestTimeoutSeconds)*time.Second),
	)

	userHandler := func(rule ratelimiter.Rule, handler http.Handler) http.Handler {
		return httpStack(middleware.LimitUser(rateLimiter, rule)(handler))
	}

	router := http.NewServeMux()

	// The middleware stack is applied per route: the mux sets r.Pattern
	// before calling the handler, so access logs contain the matched route.
	router.Handle("GET /me", userHandler(readRule, http.HandlerFunc(profileHandler.GetMe)))
	router.Handle("PUT /me", userHandler(writeRule, http.HandlerFunc(profileHandler.UpdateMe)))
	router.Handle("POST /me/photo", userHandler(heavyRule, http.HandlerFunc(profileHandler.UploadPhoto)))
	router.Handle("DELETE /me/photo", userHandler(heavyRule, http.HandlerFunc(profileHandler.DeletePhoto)))

	router.Handle("GET /avatars", userHandler(readRule, http.HandlerFunc(profileHandler.GetAvatars)))
	router.Handle("GET /profiles/by-login", userHandler(readRule, http.HandlerFunc(profileHandler.GetByLogin)))
	router.Handle("GET /profiles/{userId}", userHandler(readRule, http.HandlerFunc(profileHandler.GetByID)))
	router.Handle(
		"GET /profiles/{userId}/avatar",
		publicStack(middleware.LimitIP(rateLimiter, publicReadRule)(http.HandlerFunc(profileHandler.GetAvatar))),
	)

	return router
}
