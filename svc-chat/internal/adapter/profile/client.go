package profile

import (
	"context"
	"uuid"

	"github.com/kkonst40/svc-chat/internal/domain/model"
	pb "github.com/kkonst40/svc-chat/internal/gen/profile"
)

// Service resolves public user data through the svc-profile gRPC API.
type Service struct {
	client pb.ProfileServiceClient
}

func NewClient(client pb.ProfileServiceClient) *Service {
	return &Service{client: client}
}

func (c *Service) GetUsersByIDs(
	ctx context.Context,
	userIDs []uuid.UUID,
) ([]model.UserInfo, error) {
	ids := make([]string, len(userIDs))
	for i, userID := range userIDs {
		ids[i] = userID.String()
	}

	resp, err := c.client.GetUsersByIDs(ctx, &pb.GetUsersByIDsRequest{
		Ids: ids,
	})
	if err != nil {
		return nil, err
	}

	return parseUsers(resp.GetUsers()), nil
}

func (c *Service) GetUsersByLogins(
	ctx context.Context,
	logins []string,
) ([]model.UserInfo, error) {
	resp, err := c.client.GetUsersByLogins(ctx, &pb.GetUsersByLoginsRequest{
		Logins: logins,
	})
	if err != nil {
		return nil, err
	}

	return parseUsers(resp.GetUsers()), nil
}

func parseUsers(users []*pb.UserInfo) []model.UserInfo {
	result := make([]model.UserInfo, 0, len(users))
	for _, user := range users {
		parsedID, err := uuid.Parse(user.GetId())
		if err != nil {
			continue
		}

		result = append(result, model.UserInfo{
			ID:        parsedID,
			Login:     user.GetLogin(),
			Nickname:  user.GetNickname(),
			AvatarURL: user.GetAvatarUrl(),
			Revision:  user.GetRevision(),
		})
	}

	return result
}
