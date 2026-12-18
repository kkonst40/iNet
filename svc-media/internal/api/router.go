package api

import (
	"net/http"
	"time"

	internalmediahandler "github.com/kkonst40/svc-media/internal/api/handler/internalmedia"
	mediahandler "github.com/kkonst40/svc-media/internal/api/handler/media"
	"github.com/kkonst40/svc-media/internal/api/limit/ratelimiter"
	"github.com/kkonst40/svc-media/internal/api/middleware"
	"github.com/kkonst40/svc-media/internal/config"
	"github.com/kkonst40/svc-media/internal/service/auth"
)

func NewRouter(
	mediaHandler *mediahandler.Handler,
	internalHandler *internalmediahandler.Handler,
	tokenValidator *auth.TokenValidator,
	rateLimiter ratelimiter.Limiter,
	cfg *config.Config,
) http.Handler {
	timeout := time.Duration(cfg.RequestTimeoutSeconds) * time.Second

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

	publicStack := middleware.CreateStack(
		middleware.Logger,
		middleware.Recovery,
		middleware.Metrics,
		middleware.Timeout(timeout),
		middleware.Auth(tokenValidator),
	)

	internalStack := middleware.CreateStack(
		middleware.Logger,
		middleware.Recovery,
		middleware.Metrics,
		middleware.Timeout(timeout),
		middleware.InternalAuth(cfg.InternalToken),
	)

	public := http.NewServeMux()
	public.Handle(
		"POST /uploads",
		publicStack(middleware.LimitUser(rateLimiter, heavyRule)(http.HandlerFunc(mediaHandler.Upload))),
	)
	public.Handle(
		"DELETE /uploads/{mediaId}",
		publicStack(middleware.LimitUser(rateLimiter, writeRule)(http.HandlerFunc(mediaHandler.Delete))),
	)

	internal := http.NewServeMux()
	internal.Handle("POST /media/attach", internalStack(http.HandlerFunc(internalHandler.Attach)))
	internal.Handle("POST /media/link", internalStack(http.HandlerFunc(internalHandler.Link)))
	internal.Handle("POST /media/detach", internalStack(http.HandlerFunc(internalHandler.Detach)))
	internal.Handle("GET /media/assets", internalStack(http.HandlerFunc(internalHandler.Batch)))
	internal.Handle("GET /media/assets/{mediaId}/content", internalStack(http.HandlerFunc(internalHandler.Content)))

	root := http.NewServeMux()
	root.Handle("/", public)
	root.Handle("/internal/", http.StripPrefix("/internal", internal))

	return root
}
