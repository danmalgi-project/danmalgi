package test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/danmalgi-project/danmalgi-chat-server/internal/domain"
	"github.com/danmalgi-project/danmalgi-chat-server/internal/repository"
	"github.com/go-redis/redismock/v9"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	presenceInstance = "inst-a"
	presenceTTL      = 60 * time.Second
	presenceNowMs    = int64(1_000_000)
	presenceExpireAt = float64(presenceNowMs + 60_000)
)

func newPresenceRepository(t *testing.T) (*repository.PresenceRepositoryImpl, redismock.ClientMock) {
	t.Helper()
	db, redisMock := redismock.NewClientMock()
	now := func() time.Time { return time.UnixMilli(presenceNowMs) }
	return repository.NewPresenceRepository(db, presenceInstance, presenceTTL, now), redisMock
}

// Add는 만료된 멤버를 치우고, 자기 멤버를 만료 시각 score로 넣고, 키 수명을 늘린다.
func TestAdd_TrimsExpiredAndSetsExpiry(t *testing.T) {
	sut, redisMock := newPresenceRepository(t)

	redisMock.ExpectZRemRangeByScore("presence:user:7", "-inf", "1000000").SetVal(0)
	redisMock.ExpectZAdd("presence:user:7", redis.Z{Score: presenceExpireAt, Member: "inst-a:sub-1"}).SetVal(1)
	redisMock.ExpectPExpire("presence:user:7", presenceTTL).SetVal(true)

	require.NoError(t, sut.Add(context.Background(), 7, "sub-1"))
	assert.NoError(t, redisMock.ExpectationsWereMet())
}

// Remove는 자기 구독의 멤버만 지운다. 같은 기기의 새 구독 멤버는 남는다.
func TestRemove_RemovesOwnMemberOnly(t *testing.T) {
	sut, redisMock := newPresenceRepository(t)

	redisMock.ExpectZRem("presence:user:7", "inst-a:sub-old").SetVal(1)

	require.NoError(t, sut.Remove(context.Background(), 7, "sub-old"))
	assert.NoError(t, redisMock.ExpectationsWereMet())
}

// Refresh는 XX 없이 ZADD한다. Add가 실패했거나 키가 만료된 구독도 다시 들어간다.
func TestRefresh_UpsertsAndExtendsKey(t *testing.T) {
	sut, redisMock := newPresenceRepository(t)

	redisMock.ExpectZAdd("presence:user:7", redis.Z{Score: presenceExpireAt, Member: "inst-a:sub-1"}).SetVal(0)
	redisMock.ExpectPExpire("presence:user:7", presenceTTL).SetVal(true)
	redisMock.ExpectZAdd("presence:user:8", redis.Z{Score: presenceExpireAt, Member: "inst-a:sub-2"}).SetVal(1)
	redisMock.ExpectPExpire("presence:user:8", presenceTTL).SetVal(true)

	err := sut.Refresh(context.Background(), []domain.Subscription{
		{ID: "sub-1", UserID: 7},
		{ID: "sub-2", UserID: 8},
	})

	require.NoError(t, err)
	assert.NoError(t, redisMock.ExpectationsWereMet())
}

func TestRefresh_Empty_NoCommands(t *testing.T) {
	sut, redisMock := newPresenceRepository(t)

	require.NoError(t, sut.Refresh(context.Background(), nil))
	assert.NoError(t, redisMock.ExpectationsWereMet())
}

func TestRemoveAll_RemovesEachMember(t *testing.T) {
	sut, redisMock := newPresenceRepository(t)

	redisMock.ExpectZRem("presence:user:7", "inst-a:sub-1").SetVal(1)
	redisMock.ExpectZRem("presence:user:8", "inst-a:sub-2").SetVal(1)

	err := sut.RemoveAll(context.Background(), []domain.Subscription{
		{ID: "sub-1", UserID: 7},
		{ID: "sub-2", UserID: 8},
	})

	require.NoError(t, err)
	assert.NoError(t, redisMock.ExpectationsWereMet())
}

func expectAlive(redisMock redismock.ClientMock, userKey string, members ...string) {
	redisMock.ExpectZRangeByScore(userKey, &redis.ZRangeBy{Min: "(1000000", Max: "+inf"}).SetVal(members)
}

// 자기 인스턴스의 멤버만 있는 유저는 "다른 곳에서 온라인"이 아니다.
func TestOnlineElsewhere_ExcludesOwnInstance(t *testing.T) {
	sut, redisMock := newPresenceRepository(t)

	expectAlive(redisMock, "presence:user:7", "inst-a:sub-1")

	online, err := sut.OnlineElsewhere(context.Background(), []int64{7})

	require.NoError(t, err)
	assert.Empty(t, online)
	assert.NoError(t, redisMock.ExpectationsWereMet())
}

func TestOnlineElsewhere_IncludesOtherInstance(t *testing.T) {
	sut, redisMock := newPresenceRepository(t)

	expectAlive(redisMock, "presence:user:7", "inst-a:sub-1", "inst-b:sub-9")
	expectAlive(redisMock, "presence:user:8")

	online, err := sut.OnlineElsewhere(context.Background(), []int64{7, 8})

	require.NoError(t, err)
	assert.Equal(t, map[int64]struct{}{7: {}}, online)
	assert.NoError(t, redisMock.ExpectationsWereMet())
}

func TestOnlineElsewhere_Empty_NoCommands(t *testing.T) {
	sut, redisMock := newPresenceRepository(t)

	online, err := sut.OnlineElsewhere(context.Background(), nil)

	require.NoError(t, err)
	assert.Empty(t, online)
	assert.NoError(t, redisMock.ExpectationsWereMet())
}

func TestOnlineElsewhere_RedisError_ReturnsError(t *testing.T) {
	sut, redisMock := newPresenceRepository(t)

	redisMock.ExpectZRangeByScore("presence:user:7", &redis.ZRangeBy{Min: "(1000000", Max: "+inf"}).
		SetErr(errors.New("redis down"))

	_, err := sut.OnlineElsewhere(context.Background(), []int64{7})

	require.Error(t, err)
}
