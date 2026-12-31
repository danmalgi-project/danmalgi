package service_test

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/danmalgi-project/danmalgi-webrtc-server/internal/domain"
	fakeredis "github.com/danmalgi-project/danmalgi-webrtc-server/internal/redis"
	"github.com/danmalgi-project/danmalgi-webrtc-server/internal/usecase/service"
	user_storev1 "github.com/danmalgi-project/danmalgi-webrtc-server/pkg/gen/private/user_store/v1"
	"github.com/pkg/errors"
	"go.uber.org/fx/fxtest"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// stubUserStoreClient는 유저 없이 err 를 돌려준다. err 가 nil 이면 에러 없이 빈 목록이다.
type stubUserStoreClient struct{ err error }

func (s stubUserStoreClient) GetUsers(context.Context, *user_storev1.GetUsersRequest, ...grpc.CallOption) (*user_storev1.GetUsersResponse, error) {
	if s.err != nil {
		return nil, s.err
	}
	return &user_storev1.GetUsersResponse{}, nil
}

func newUserService(t *testing.T, client user_storev1.UserStoreServiceClient) *service.UserService {
	t.Helper()
	lc := fxtest.NewLifecycle(t)
	redisClient, err := fakeredis.NewFakeRedis(lc, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatalf("NewFakeRedis 실패: %v", err)
	}
	lc.RequireStart()
	t.Cleanup(lc.RequireStop)
	return service.NewUserService(redisClient, client)
}

func TestGetUserByIDReturnsUserNotFound(t *testing.T) {
	cases := map[string]stubUserStoreClient{
		"api 가 NOT_FOUND 로 답함": {err: status.Error(codes.NotFound, "user not found: 404")},
		"api 가 에러 없이 빈 목록을 줌":  {},
	}
	for name, client := range cases {
		t.Run(name, func(t *testing.T) {
			user, err := newUserService(t, client).GetUserByID(context.Background(), 404)

			if !errors.Is(err, domain.ErrUserNotFound) {
				t.Fatalf("err = %v, want domain.ErrUserNotFound", err)
			}
			if user != nil {
				t.Errorf("user = %+v, want nil", user)
			}
		})
	}
}

func TestGetUserByIDKeepsOtherAPIStatus(t *testing.T) {
	client := stubUserStoreClient{err: status.Error(codes.Unavailable, "api down")}

	_, err := newUserService(t, client).GetUserByID(context.Background(), 1)

	if errors.Is(err, domain.ErrUserNotFound) {
		t.Fatalf("err = %v, Unavailable 을 유저 없음으로 바꾸면 안 된다", err)
	}
	if status.Code(err) != codes.Unavailable {
		t.Errorf("status = %v, want Unavailable", status.Code(err))
	}
}
