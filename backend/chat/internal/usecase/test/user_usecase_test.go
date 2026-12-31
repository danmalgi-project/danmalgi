package test

import (
	"context"
	"testing"

	"github.com/danmalgi-project/danmalgi-chat-server/internal/domain"
	"github.com/danmalgi-project/danmalgi-chat-server/internal/usecase"
	user_storev1 "github.com/danmalgi-project/danmalgi-chat-server/pkg/gen/private/user_store/v1"
	"github.com/go-redis/redismock/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// fakeUserStoreClient는 UserStoreServiceClient를 구현하는 테스트용 fake.
type fakeUserStoreClient struct {
	users       []*user_storev1.User
	callCount   int
	lastRequest *user_storev1.GetUsersRequest
	err         error
}

func (f *fakeUserStoreClient) GetUsers(_ context.Context, req *user_storev1.GetUsersRequest, _ ...grpc.CallOption) (*user_storev1.GetUsersResponse, error) {
	f.callCount++
	f.lastRequest = req
	if f.err != nil {
		return nil, f.err
	}
	return &user_storev1.GetUsersResponse{Users: f.users}, nil
}

// marshalUser는 캐시 픽스처를 domain.User의 실제 직렬화 계약(MarshalBinary)으로 생성한다.
// 수기 JSON 리터럴을 쓰면 필드명 표기가 틀려도 테스트는 통과하고 프로덕션에서만
// 전 필드 zero value가 되는 조용한 실패를 놓치게 되므로 반드시 이 경로로 만든다.
func marshalUser(t *testing.T, u *domain.User) string {
	t.Helper()
	b, err := u.MarshalBinary()
	require.NoError(t, err)
	return string(b)
}

func TestGetUserByID_MapsAllFields(t *testing.T) {
	rdb, rMock := redismock.NewClientMock()
	rMock.ExpectGet("user:1").RedisNil()

	fake := &fakeUserStoreClient{
		users: []*user_storev1.User{
			{
				Id:              1,
				Email:           "test@example.com",
				Name:            "TestUser",
				Tag:             "0001",
				Status:          1,
				ProfileImageUrl: "https://cdn.example.com/img.webp",
			},
		},
	}
	sut := usecase.NewUserService(rdb, fake)

	user, err := sut.GetUserByID(context.Background(), 1)

	require.NoError(t, err)
	assert.Equal(t, int64(1), user.ID)
	assert.Equal(t, "test@example.com", user.Email)
	assert.Equal(t, "TestUser", user.Name)
	assert.Equal(t, "0001", user.Tag)
	assert.Equal(t, 1, user.Status)
	assert.Equal(t, "https://cdn.example.com/img.webp", user.ProfileImageUrl)
	require.NoError(t, rMock.ExpectationsWereMet())
}

func TestGetUsersByIDs_MapsAllFields(t *testing.T) {
	rdb, rMock := redismock.NewClientMock()
	rMock.ExpectMGet("user:10", "user:20").SetVal([]any{nil, nil})

	fake := &fakeUserStoreClient{
		users: []*user_storev1.User{
			{
				Id:              10,
				Email:           "a@example.com",
				Name:            "UserA",
				Tag:             "1111",
				Status:          1,
				ProfileImageUrl: "https://cdn.example.com/a.webp",
			},
			{
				Id:              20,
				Email:           "b@example.com",
				Name:            "UserB",
				Tag:             "2222",
				Status:          0,
				ProfileImageUrl: "",
			},
		},
	}
	sut := usecase.NewUserService(rdb, fake)

	userMap, err := sut.GetUsersByIDs(context.Background(), []string{"10", "20"})

	require.NoError(t, err)
	require.Len(t, userMap, 2)

	userA := userMap["10"]
	assert.Equal(t, int64(10), userA.ID)
	assert.Equal(t, 1, userA.Status)
	assert.Equal(t, "https://cdn.example.com/a.webp", userA.ProfileImageUrl)

	userB := userMap["20"]
	assert.Equal(t, int64(20), userB.ID)
	assert.Equal(t, 0, userB.Status)
	assert.Equal(t, "", userB.ProfileImageUrl)
	require.NoError(t, rMock.ExpectationsWereMet())
}

func TestGetUsersByIDs_CacheHit_DoesNotCallGRPC(t *testing.T) {
	rdb, rMock := redismock.NewClientMock()

	cachedA := &domain.User{
		ID:              10,
		Email:           "cached-a@example.com",
		Name:            "CachedA",
		Tag:             "1111",
		DeviceId:        "device-a",
		Status:          1,
		ProfileImageUrl: "https://cdn.example.com/cached-a.webp",
	}
	cachedB := &domain.User{
		ID:              20,
		Email:           "cached-b@example.com",
		Name:            "CachedB",
		Tag:             "2222",
		DeviceId:        "device-b",
		Status:          0,
		ProfileImageUrl: "https://cdn.example.com/cached-b.webp",
	}
	rMock.ExpectMGet("user:10", "user:20").
		SetVal([]any{marshalUser(t, cachedA), marshalUser(t, cachedB)})

	// fake는 캐시와 구별되는 값으로 채운다. 반환값이 캐시에서 왔음을 증명하기 위함.
	fake := &fakeUserStoreClient{
		users: []*user_storev1.User{
			{Id: 10, Email: "grpc-a@example.com", Name: "GrpcA", Tag: "9999", Status: 9, ProfileImageUrl: "https://cdn.example.com/grpc-a.webp"},
			{Id: 20, Email: "grpc-b@example.com", Name: "GrpcB", Tag: "8888", Status: 8, ProfileImageUrl: "https://cdn.example.com/grpc-b.webp"},
		},
	}
	sut := usecase.NewUserService(rdb, fake)

	userMap, err := sut.GetUsersByIDs(context.Background(), []string{"10", "20"})

	require.NoError(t, err)
	assert.Equal(t, 0, fake.callCount, "캐시 전체 히트 시 gRPC를 호출하면 안 된다")
	require.Len(t, userMap, 2)

	// 맵 키는 prefix 없는 raw ID여야 한다. chat_usecase.go의 userMap[dm.UserID] 조회 규약.
	require.Contains(t, userMap, "10")
	require.Contains(t, userMap, "20")
	assert.NotContains(t, userMap, "user:10")
	assert.NotContains(t, userMap, "user:20")

	userA := userMap["10"]
	assert.Equal(t, int64(10), userA.ID)
	assert.Equal(t, "cached-a@example.com", userA.Email)
	assert.Equal(t, "CachedA", userA.Name)
	assert.Equal(t, "1111", userA.Tag)
	assert.Equal(t, "device-a", userA.DeviceId)
	assert.Equal(t, 1, userA.Status)
	assert.Equal(t, "https://cdn.example.com/cached-a.webp", userA.ProfileImageUrl)

	userB := userMap["20"]
	assert.Equal(t, int64(20), userB.ID)
	assert.Equal(t, "cached-b@example.com", userB.Email)
	assert.Equal(t, "CachedB", userB.Name)
	assert.Equal(t, "2222", userB.Tag)
	assert.Equal(t, "device-b", userB.DeviceId)
	assert.Equal(t, 0, userB.Status)
	assert.Equal(t, "https://cdn.example.com/cached-b.webp", userB.ProfileImageUrl)

	require.NoError(t, rMock.ExpectationsWereMet())
}

func TestGetUsersByIDs_PartialCacheHit(t *testing.T) {
	rdb, rMock := redismock.NewClientMock()

	cachedA := &domain.User{
		ID:              10,
		Email:           "cached-a@example.com",
		Name:            "CachedA",
		Tag:             "1111",
		Status:          1,
		ProfileImageUrl: "https://cdn.example.com/cached-a.webp",
	}
	rMock.ExpectMGet("user:10", "user:20").SetVal([]any{marshalUser(t, cachedA), nil})

	fake := &fakeUserStoreClient{
		users: []*user_storev1.User{
			{Id: 20, Email: "grpc-b@example.com", Name: "GrpcB", Tag: "2222", Status: 0, ProfileImageUrl: "https://cdn.example.com/grpc-b.webp"},
		},
	}
	sut := usecase.NewUserService(rdb, fake)

	userMap, err := sut.GetUsersByIDs(context.Background(), []string{"10", "20"})

	require.NoError(t, err)
	assert.Equal(t, 1, fake.callCount)
	require.NotNil(t, fake.lastRequest)
	// 히트분(10)은 재요청되지 않아야 한다.
	assert.Equal(t, []int64{20}, fake.lastRequest.UserIds)

	require.Len(t, userMap, 2)
	require.Contains(t, userMap, "10")
	require.Contains(t, userMap, "20")

	userA := userMap["10"]
	assert.Equal(t, int64(10), userA.ID)
	assert.Equal(t, "CachedA", userA.Name)
	assert.Equal(t, "https://cdn.example.com/cached-a.webp", userA.ProfileImageUrl)

	userB := userMap["20"]
	assert.Equal(t, int64(20), userB.ID)
	assert.Equal(t, "GrpcB", userB.Name)
	assert.Equal(t, "https://cdn.example.com/grpc-b.webp", userB.ProfileImageUrl)

	require.NoError(t, rMock.ExpectationsWereMet())
}

func TestGetUsersByIDs_CorruptedCacheValue_FallsBackToGRPC(t *testing.T) {
	rdb, rMock := redismock.NewClientMock()
	rMock.ExpectMGet("user:10", "user:20").SetVal([]any{"not-json", nil})

	fake := &fakeUserStoreClient{
		users: []*user_storev1.User{
			{Id: 10, Email: "grpc-a@example.com", Name: "GrpcA", Tag: "1111", Status: 1, ProfileImageUrl: "https://cdn.example.com/grpc-a.webp"},
			{Id: 20, Email: "grpc-b@example.com", Name: "GrpcB", Tag: "2222", Status: 0, ProfileImageUrl: "https://cdn.example.com/grpc-b.webp"},
		},
	}
	sut := usecase.NewUserService(rdb, fake)

	userMap, err := sut.GetUsersByIDs(context.Background(), []string{"10", "20"})

	require.NoError(t, err)
	assert.Equal(t, 1, fake.callCount)
	require.NotNil(t, fake.lastRequest)
	// 손상된 값은 미스로 강등되어 두 ID 모두 gRPC로 요청된다.
	assert.Equal(t, []int64{10, 20}, fake.lastRequest.UserIds)
	require.Len(t, userMap, 2)
	assert.Equal(t, "GrpcA", userMap["10"].Name)
	assert.Equal(t, "GrpcB", userMap["20"].Name)

	require.NoError(t, rMock.ExpectationsWereMet())
}

func TestGetUserByID_CacheHit_DoesNotCallGRPC(t *testing.T) {
	rdb, rMock := redismock.NewClientMock()

	cached := &domain.User{
		ID:              1,
		Email:           "cached@example.com",
		Name:            "CachedUser",
		Tag:             "0001",
		DeviceId:        "device-1",
		Status:          1,
		ProfileImageUrl: "https://cdn.example.com/cached.webp",
	}
	rMock.ExpectGet("user:1").SetVal(marshalUser(t, cached))

	fake := &fakeUserStoreClient{
		users: []*user_storev1.User{
			{Id: 1, Email: "grpc@example.com", Name: "GrpcUser", Tag: "9999", Status: 9, ProfileImageUrl: "https://cdn.example.com/grpc.webp"},
		},
	}
	sut := usecase.NewUserService(rdb, fake)

	user, err := sut.GetUserByID(context.Background(), 1)

	require.NoError(t, err)
	assert.Equal(t, 0, fake.callCount, "캐시 히트 시 gRPC를 호출하면 안 된다")
	assert.Equal(t, int64(1), user.ID)
	assert.Equal(t, "cached@example.com", user.Email)
	assert.Equal(t, "CachedUser", user.Name)
	assert.Equal(t, "0001", user.Tag)
	assert.Equal(t, "device-1", user.DeviceId)
	assert.Equal(t, 1, user.Status)
	assert.Equal(t, "https://cdn.example.com/cached.webp", user.ProfileImageUrl)

	require.NoError(t, rMock.ExpectationsWereMet())
}

// backend가 쓰는 실제 캐시 포맷을 리터럴로 고정한다.
// marshalUser 규약의 예외: 외부 계약 자체를 검증하는 테스트다.
func TestGetUserByID_CacheHit_NewCacheFormat(t *testing.T) {
	rdb, rMock := redismock.NewClientMock()
	rMock.ExpectGet("user:1").SetVal(`{"id":1,"email":"cached@example.com","name":"CachedUser","tag":"0001","deviceId":"device-1","status":1,"profileImageUrl":"https://cdn.example.com/cached.webp"}`)

	fake := &fakeUserStoreClient{}
	sut := usecase.NewUserService(rdb, fake)

	user, err := sut.GetUserByID(context.Background(), 1)

	require.NoError(t, err)
	assert.Equal(t, 0, fake.callCount)
	assert.Equal(t, &domain.User{
		ID:              1,
		Email:           "cached@example.com",
		Name:            "CachedUser",
		Tag:             "0001",
		DeviceId:        "device-1",
		Status:          1,
		ProfileImageUrl: "https://cdn.example.com/cached.webp",
	}, user)

	require.NoError(t, rMock.ExpectationsWereMet())
}

// api가 NOT_FOUND로 답하거나 에러 없이 빈 목록을 돌려주면 패닉하지 않고 ErrUserNotFound를 반환해야 한다.
func TestGetUserByID_ReturnsUserNotFound(t *testing.T) {
	cases := map[string]*fakeUserStoreClient{
		"api가 NOT_FOUND로 답함": {err: status.Error(codes.NotFound, "user not found: 404")},
		"api가 에러 없이 빈 목록을 줌": {},
	}
	for name, fake := range cases {
		t.Run(name, func(t *testing.T) {
			rdb, rMock := redismock.NewClientMock()
			rMock.ExpectGet("user:404").RedisNil()

			user, err := usecase.NewUserService(rdb, fake).GetUserByID(context.Background(), 404)

			require.ErrorIs(t, err, domain.ErrUserNotFound)
			assert.Nil(t, user)
			require.NoError(t, rMock.ExpectationsWereMet())
		})
	}
}

// NOT_FOUND가 아닌 api 에러는 유저 없음으로 바꾸지 않고 status를 유지한다.
func TestGetUserByID_KeepsOtherAPIStatus(t *testing.T) {
	rdb, rMock := redismock.NewClientMock()
	rMock.ExpectGet("user:1").RedisNil()

	_, err := usecase.NewUserService(rdb, &fakeUserStoreClient{err: status.Error(codes.Unavailable, "api down")}).
		GetUserByID(context.Background(), 1)

	require.NotErrorIs(t, err, domain.ErrUserNotFound)
	assert.Equal(t, codes.Unavailable, status.Code(err))
}
