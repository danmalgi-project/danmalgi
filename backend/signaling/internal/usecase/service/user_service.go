package service

import (
	"context"
	"fmt"

	"github.com/danmalgi-project/danmalgi-webrtc-server/internal/domain"
	user_storev1 "github.com/danmalgi-project/danmalgi-webrtc-server/pkg/gen/private/user_store/v1"
	"github.com/pkg/errors"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type UserService struct {
	redis              *redis.Client
	internalUserClient user_storev1.UserStoreServiceClient
}

func NewUserService(
	redis *redis.Client,
	internalUserClient user_storev1.UserStoreServiceClient,
) *UserService {
	return &UserService{
		redis:              redis,
		internalUserClient: internalUserClient,
	}
}

func (u *UserService) GetUserByID(ctx context.Context, userID int64) (*domain.User, error) {
	user := &domain.User{}
	err := u.redis.Get(ctx, fmt.Sprintf("user:%d", userID)).Scan(user)
	if err == nil {
		return user, nil
	}
	if err != redis.Nil {
		return nil, errors.WithStack(err)
	}

	response, err := u.internalUserClient.GetUsers(ctx, &user_storev1.GetUsersRequest{UserIds: []int64{userID}})
	if status.Code(err) == codes.NotFound {
		return nil, errors.WithStack(domain.ErrUserNotFound)
	}
	if err != nil {
		return nil, errors.WithStack(err)
	}

	if len(response.Users) == 0 {
		return nil, errors.WithStack(domain.ErrUserNotFound)
	}
	proto := response.Users[0]
	return &domain.User{
		ID:              proto.Id,
		Email:           proto.Email,
		Name:            proto.Name,
		Tag:             proto.Tag,
		Status:          int(proto.Status),
		ProfileImageUrl: proto.ProfileImageUrl,
	}, nil
}
