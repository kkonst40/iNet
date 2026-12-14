package sso

import (
	"context"
	"fmt"
	"uuid"

	errs "github.com/kkonst40/svc-profile/internal/domain/errors"
	"github.com/kkonst40/svc-profile/internal/domain/model"
	pb "github.com/kkonst40/svc-profile/internal/gen/user"
)

// Service resolves users through the svc-sso gRPC API. It is used only
// when a profile has not been created yet.
type Service struct {
	client pb.UserServiceClient
}

func NewClient(client pb.UserServiceClient) *Service {
	return &Service{client: client}
}

func (c *Service) GetUserByID(
	ctx context.Context,
	userID uuid.UUID,
) (model.UserInfo, error) {
	users, err := c.GetUsersByIDs(ctx, []uuid.UUID{userID})
	if err != nil {
		return model.UserInfo{}, err
	}
	if len(users) == 0 {
		return model.UserInfo{}, errs.ErrUserNotFound
	}

	return users[0], nil
}

func (c *Service) GetUserByLogin(
	ctx context.Context,
	login string,
) (model.UserInfo, error) {
	users, err := c.GetUsersByLogins(ctx, []string{login})
	if err != nil {
		return model.UserInfo{}, err
	}
	if len(users) == 0 {
		return model.UserInfo{}, errs.ErrUserNotFound
	}

	return users[0], nil
}

func (c *Service) GetUsersByIDs(
	ctx context.Context,
	userIDs []uuid.UUID,
) ([]model.UserInfo, error) {
	ids := make([]string, len(userIDs))
	for i, userID := range userIDs {
		ids[i] = userID.String()
	}

	resp, err := c.client.GetUsersLogins(ctx, &pb.GetUsersLoginsRequest{
		Ids: ids,
	})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errs.ErrExternalService, err)
	}

	return parseUsers(resp.GetUsers()), nil
}

func (c *Service) GetUsersByLogins(
	ctx context.Context,
	logins []string,
) ([]model.UserInfo, error) {
	resp, err := c.client.GetUsersIDs(ctx, &pb.GetUsersIDsRequest{
		Logins: logins,
	})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errs.ErrExternalService, err)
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
			ID:           parsedID,
			Login:        user.GetLogin(),
			LoginVersion: user.GetLoginVersion(),
		})
	}

	return result
}
