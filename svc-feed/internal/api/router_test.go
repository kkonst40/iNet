package api_test

import (
	"testing"

	"github.com/kkonst40/svc-feed/internal/api"
	"github.com/kkonst40/svc-feed/internal/api/handler"
	commenthandler "github.com/kkonst40/svc-feed/internal/api/handler/comment"
	feedhandler "github.com/kkonst40/svc-feed/internal/api/handler/feed"
	likehandler "github.com/kkonst40/svc-feed/internal/api/handler/like"
	posthandler "github.com/kkonst40/svc-feed/internal/api/handler/post"
	profilehandler "github.com/kkonst40/svc-feed/internal/api/handler/profile"
	subscriptionhandler "github.com/kkonst40/svc-feed/internal/api/handler/subscription"
	"github.com/kkonst40/svc-feed/internal/config"
)

func TestNewRouterDoesNotPanic(t *testing.T) {
	validator := handler.NewValidator()

	router := api.NewRouter(
		feedhandler.New(nil),
		posthandler.New(nil, validator),
		likehandler.New(nil),
		commenthandler.New(nil, validator),
		subscriptionhandler.New(nil),
		profilehandler.New(nil),
		nil,
		nil,
		&config.Config{RequestTimeoutSeconds: 5},
	)

	if router == nil {
		t.Fatal("router is nil")
	}
}
