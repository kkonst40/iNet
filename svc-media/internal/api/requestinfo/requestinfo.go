package requestinfo

import (
	"context"
	"sync"
	"uuid"
)

type ctxKey struct{}

var infoKey = ctxKey{}

type Info struct {
	mu sync.RWMutex

	requestID string
	userID    string

	errorKind string
	err       error

	rateLimitScope string
	rateLimitClass string
	clientIP       string
	rateLimit      float64
	rateLimited    bool
}

func New(requestID uuid.UUID) *Info {
	return &Info{requestID: requestID.String()}
}

func WithContext(ctx context.Context, info *Info) context.Context {
	return context.WithValue(ctx, infoKey, info)
}

func FromContext(ctx context.Context) *Info {
	info, _ := ctx.Value(infoKey).(*Info)

	return info
}

func (i *Info) RequestID() string {
	i.mu.RLock()
	defer i.mu.RUnlock()

	return i.requestID
}

func (i *Info) SetUserID(userID uuid.UUID) {
	if userID == uuid.Nil() {
		return
	}

	i.mu.Lock()
	defer i.mu.Unlock()

	i.userID = userID.String()
}

func (i *Info) UserID() string {
	i.mu.RLock()
	defer i.mu.RUnlock()

	return i.userID
}

func (i *Info) SetError(kind string, err error) {
	i.mu.Lock()
	defer i.mu.Unlock()

	i.errorKind = kind
	i.err = err
}

func (i *Info) Error() (string, error) {
	i.mu.RLock()
	defer i.mu.RUnlock()

	return i.errorKind, i.err
}

func (i *Info) SetRateLimit(scope, class, clientIP string, limit float64) {
	i.mu.Lock()
	defer i.mu.Unlock()

	i.rateLimitScope = scope
	i.rateLimitClass = class
	i.clientIP = clientIP
	i.rateLimit = limit
	i.rateLimited = true
}

func (i *Info) RateLimit() (scope, class, clientIP string, limit float64, ok bool) {
	i.mu.RLock()
	defer i.mu.RUnlock()

	return i.rateLimitScope, i.rateLimitClass, i.clientIP, i.rateLimit, i.rateLimited
}
