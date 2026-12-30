package usecase

import (
	"context"
	"fmt"
	"strconv"

	"github.com/danmalgi-project/danmalgi-chat-server/internal/domain"
	user_storev1 "github.com/danmalgi-project/danmalgi-chat-server/pkg/gen/private/user_store/v1"
	"github.com/pkg/errors"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type UserUsecase interface {
	GetUserByID(ctx context.Context, userID int64) (*domain.User, error)
	GetUsersByIDs(ctx context.Context, userIDs []string) (map[string]*domain.User, error)
}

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

// userCacheKey는 raw 유저 ID 문자열로 Redis 캐시 키를 조립한다. (예: 12 -> user 12 키)
// 유저 캐시 키 포맷의 단일 소스이므로 다른 곳에서 직접 조립하지 않는다.
func userCacheKey(userID string) string {
	return "user:" + userID
}

// userCacheKeyOf는 int64 유저 ID로 캐시 키를 조립한다.
func userCacheKeyOf(userID int64) string {
	return userCacheKey(strconv.FormatInt(userID, 10))
}

// userCacheKeys는 raw 유저 ID 슬라이스를 캐시 키 슬라이스로 변환한다. 순서를 보존한다.
func userCacheKeys(userIDs []string) []string {
	keys := make([]string, len(userIDs))
	for i, id := range userIDs {
		keys[i] = userCacheKey(id)
	}
	return keys
}

func (u *UserService) GetUserByID(ctx context.Context, userID int64) (*domain.User, error) {
	user := &domain.User{}
	err := u.redis.Get(ctx, userCacheKeyOf(userID)).Scan(user)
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

// GetUsersByIDs는 Redis 캐시에서 유저 정보를 조회하고, 캐시 미스 시 내부 API에서 가져온다.
func (u *UserService) GetUsersByIDs(ctx context.Context, userIDs []string) (map[string]*domain.User, error) {
	userMap := make(map[string]*domain.User)
	missedIDs := make([]int64, 0)

	// MGET 인자는 캐시 키지만, userMap의 키와 ParseInt 대상은 반드시 raw userIDs[i]여야 한다.
	// (chat_usecase.go의 userMap[dm.UserID] 조회 규약)
	values, err := u.redis.MGet(ctx, userCacheKeys(userIDs)...).Result()
	if err != nil {
		return nil, err
	}

	for i, v := range values {
		if v == nil {
			id, _ := strconv.ParseInt(userIDs[i], 10, 64)
			missedIDs = append(missedIDs, id)
			continue
		}

		user := &domain.User{}
		if err := user.UnmarshalBinary([]byte(v.(string))); err != nil {
			id, _ := strconv.ParseInt(userIDs[i], 10, 64)
			missedIDs = append(missedIDs, id)
			continue
		}
		userMap[userIDs[i]] = user
	}

	if len(missedIDs) == 0 {
		return userMap, nil
	}

	response, err := u.internalUserClient.GetUsers(ctx, &user_storev1.GetUsersRequest{UserIds: missedIDs})
	if err != nil {
		return nil, err
	}

	for _, proto := range response.Users {
		userMap[fmt.Sprintf("%d", proto.Id)] = &domain.User{
			ID:              proto.Id,
			Email:           proto.Email,
			Name:            proto.Name,
			Tag:             proto.Tag,
			Status:          int(proto.Status),
			ProfileImageUrl: proto.ProfileImageUrl,
		}
	}

	return userMap, nil
}
