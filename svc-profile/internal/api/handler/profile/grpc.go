package profile

import (
	"context"
	"log/slog"
	"uuid"

	"github.com/kkonst40/svc-profile/internal/domain/model"
	pb "github.com/kkonst40/svc-profile/internal/gen/profile"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// GRPCHandler exposes the internal profile API used by other services.
type GRPCHandler struct {
	pb.UnimplementedProfileServiceServer
	profileService ProfileService
}

func NewGRPC(profileService ProfileService) *GRPCHandler {
	return &GRPCHandler{profileService: profileService}
}

func (h *GRPCHandler) GetUsersByIDs(
	ctx context.Context,
	req *pb.GetUsersByIDsRequest,
) (*pb.GetUsersResponse, error) {
	userIDs := make([]uuid.UUID, 0, len(req.GetIds()))
	for _, rawID := range req.GetIds() {
		userID, err := uuid.Parse(rawID)
		if err != nil {
			continue
		}
		userIDs = append(userIDs, userID)
	}

	users, err := h.profileService.GetUsersByIDs(ctx, userIDs)
	if err != nil {
		return nil, internalError(ctx, "get users by ids", err)
	}

	return usersResponse(users), nil
}

func (h *GRPCHandler) GetUsersByLogins(
	ctx context.Context,
	req *pb.GetUsersByLoginsRequest,
) (*pb.GetUsersResponse, error) {
	users, err := h.profileService.GetUsersByLogins(ctx, req.GetLogins())
	if err != nil {
		return nil, internalError(ctx, "get users by logins", err)
	}

	return usersResponse(users), nil
}

func usersResponse(users []model.UserInfo) *pb.GetUsersResponse {
	result := make([]*pb.UserInfo, 0, len(users))
	for _, user := range users {
		result = append(result, &pb.UserInfo{
			Id:        user.ID.String(),
			Login:     user.Login,
			Nickname:  user.Nickname,
			AvatarUrl: user.AvatarURL,
			Revision:  user.Revision,
		})
	}

	return &pb.GetUsersResponse{Users: result}
}

func internalError(ctx context.Context, operation string, err error) error {
	slog.ErrorContext(ctx, "grpc_request_failed", "operation", operation, "error", err)
	return status.Error(codes.Internal, "internal error")
}
