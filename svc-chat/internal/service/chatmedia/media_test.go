package chatmedia

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"uuid"

	"github.com/stretchr/testify/require"

	errs "github.com/kkonst40/svc-chat/internal/domain/errors"
	"github.com/kkonst40/svc-chat/internal/domain/model"
)

type fakeRepository struct {
	allowed bool
}

func (r fakeRepository) UserHasMediaAccess(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return r.allowed, nil
}

type fakeMediaClient struct {
	content model.MediaContent
	err     error
	called  bool
}

func (m *fakeMediaClient) Open(context.Context, uuid.UUID, string) (model.MediaContent, error) {
	m.called = true
	return m.content, m.err
}

func TestGetContentChecksMembership(t *testing.T) {
	media := &fakeMediaClient{}
	service := New(fakeRepository{allowed: false}, media)

	_, err := service.GetContent(context.Background(), uuid.New(), uuid.New(), "thumb")
	require.ErrorIs(t, err, errs.ErrMsgNotFound)
	require.False(t, media.called)
}

func TestGetContentReturnsMedia(t *testing.T) {
	media := &fakeMediaClient{content: model.MediaContent{
		Reader:      io.NopCloser(strings.NewReader("image")),
		ContentType: "image/jpeg",
		SizeBytes:   5,
	}}
	service := New(fakeRepository{allowed: true}, media)

	content, err := service.GetContent(context.Background(), uuid.New(), uuid.New(), "full")
	require.NoError(t, err)
	require.True(t, media.called)
	require.Equal(t, "image/jpeg", content.ContentType)
	defer func() {
		_ = content.Reader.Close()
	}()
}

func TestGetContentRejectsUnknownVariant(t *testing.T) {
	service := New(fakeRepository{allowed: true}, &fakeMediaClient{})

	_, err := service.GetContent(context.Background(), uuid.New(), uuid.New(), "original")
	require.ErrorIs(t, err, errs.ErrInvalidRequest)
}

func TestGetContentPropagatesMediaError(t *testing.T) {
	media := &fakeMediaClient{err: errors.New("media down")}
	service := New(fakeRepository{allowed: true}, media)

	_, err := service.GetContent(context.Background(), uuid.New(), uuid.New(), "thumb")
	require.Error(t, err)
}
