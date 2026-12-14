package profile

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"github.com/kkonst40/svc-profile/internal/domain/model"
	pb "github.com/kkonst40/svc-profile/internal/gen/profile"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestGRPCGetUsersByIDs(t *testing.T) {
	userID := uuid.NewV7()
	service := &fakeService{users: []model.UserInfo{{
		ID:        userID,
		Login:     "alice",
		Nickname:  "Alice",
		AvatarURL: "/media/users/alice_avatar.png",
		Revision:  42,
	}}}
	handler := NewGRPC(service)

	resp, err := handler.GetUsersByIDs(context.Background(), &pb.GetUsersByIDsRequest{
		Ids: []string{userID.String(), "not-a-uuid"},
	})
	if err != nil {
		t.Fatalf("GetUsersByIDs() error = %v", err)
	}

	if len(resp.GetUsers()) != 1 {
		t.Fatalf("len(users) = %d, want 1", len(resp.GetUsers()))
	}

	user := resp.GetUsers()[0]
	if user.GetId() != userID.String() ||
		user.GetLogin() != "alice" ||
		user.GetNickname() != "Alice" ||
		user.GetAvatarUrl() != "/media/users/alice_avatar.png" ||
		user.GetRevision() != 42 {
		t.Fatalf("unexpected user: %+v", user)
	}
}

func TestGRPCGetUsersByIDsReturnsInternalError(t *testing.T) {
	handler := NewGRPC(&fakeService{err: errors.New("database unavailable")})

	_, err := handler.GetUsersByIDs(context.Background(), &pb.GetUsersByIDsRequest{
		Ids: []string{uuid.NewV7().String()},
	})
	if status.Code(err) != codes.Internal {
		t.Fatalf("status code = %v, want %v", status.Code(err), codes.Internal)
	}
}
