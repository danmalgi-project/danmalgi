package test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/danmalgi-project/danmalgi-chat-server/internal/domain"
	"github.com/danmalgi-project/danmalgi-chat-server/internal/manager"
	repositorymocks "github.com/danmalgi-project/danmalgi-chat-server/internal/repository/mocks"
	"github.com/danmalgi-project/danmalgi-chat-server/internal/usecase"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func newPresenceUsecase(t *testing.T, interval time.Duration) (*usecase.PresenceUsecaseImpl, *repositorymocks.MockPresenceRepository, *manager.MessageQueueManager) {
	t.Helper()
	repo := repositorymocks.NewMockPresenceRepository(t)
	m := manager.NewMessageQueueManager()
	return usecase.NewPresenceUsecase(repo, m, interval), repo, m
}

// Redis 기록 실패는 스트림 연결을 막지 않는다.
func TestJoin_RepositoryError_DoesNotPanic(t *testing.T) {
	sut, repo, _ := newPresenceUsecase(t, time.Hour)
	repo.EXPECT().Add(mock.Anything, int64(7), "sub-1").Return(errors.New("redis down"))

	assert.NotPanics(t, func() { sut.Join(&domain.Subscription{ID: "sub-1", UserID: 7}) })
}

// Leave는 스트림 ctx와 무관한 살아 있는 ctx로 호출된다.
func TestLeave_UsesDetachedContext(t *testing.T) {
	sut, repo, _ := newPresenceUsecase(t, time.Hour)
	repo.EXPECT().
		Remove(mock.MatchedBy(func(ctx context.Context) bool { return ctx.Err() == nil }), int64(7), "sub-1").
		Return(nil)

	sut.Leave(&domain.Subscription{ID: "sub-1", UserID: 7})
}

// Refresh는 전달 큐에 실제로 열린 구독만 보낸다. 해제된 구독은 빠진다.
func TestRefresh_SendsCurrentSubscriptions(t *testing.T) {
	sut, repo, m := newPresenceUsecase(t, time.Hour)

	alive := m.Add(7, "phone")
	gone := m.Add(8, "phone")
	m.Del(gone)

	repo.EXPECT().
		Refresh(mock.Anything, []domain.Subscription{{ID: alive.ID, UserID: 7, DeviceID: "phone"}}).
		Return(nil)

	require.NoError(t, sut.Refresh(context.Background()))
}

// 넣는 동안 해제된 구독은 ZADD로 되살아났을 수 있으므로 다시 지운다. 남아 있는 구독은 건드리지 않는다.
func TestRefresh_RemovesSubscriptionsClosedDuringRefresh(t *testing.T) {
	sut, repo, m := newPresenceUsecase(t, time.Hour)

	m.Add(7, "phone")
	closing := m.Add(8, "phone")

	repo.EXPECT().Refresh(mock.Anything, mock.Anything).
		Run(func(context.Context, []domain.Subscription) { m.Del(closing) }).
		Return(nil)
	// mock이 strict라 다른 인자의 RemoveAll(살아 있는 구독 포함)은 실패한다.
	repo.EXPECT().
		RemoveAll(mock.Anything, []domain.Subscription{{ID: closing.ID, UserID: 8, DeviceID: "phone"}}).
		Return(nil)

	require.NoError(t, sut.Refresh(context.Background()))
}

// 넣는 동안 같은 기기가 재연결하면 이전 구독만 지운다. 멤버가 구독 ID라 새 구독은 남는다.
func TestRefresh_ReplacedDuringRefresh_RemovesOldOnly(t *testing.T) {
	sut, repo, m := newPresenceUsecase(t, time.Hour)

	old := m.Add(7, "phone")

	repo.EXPECT().Refresh(mock.Anything, mock.Anything).
		Run(func(context.Context, []domain.Subscription) { m.Add(7, "phone") }).
		Return(nil)
	repo.EXPECT().
		RemoveAll(mock.Anything, []domain.Subscription{{ID: old.ID, UserID: 7, DeviceID: "phone"}}).
		Return(nil)

	require.NoError(t, sut.Refresh(context.Background()))
}

// Refresh가 실패해도 일부는 적용됐을 수 있으므로 정리는 하고, 에러는 돌려준다.
// 정리는 취소된 ctx가 아니라 분리된 ctx로 한다.
func TestRefresh_RepositoryErrorAndCanceledContext_StillCleansUp(t *testing.T) {
	sut, repo, m := newPresenceUsecase(t, time.Hour)

	closing := m.Add(8, "phone")

	ctx, cancel := context.WithCancel(context.Background())
	repo.EXPECT().Refresh(mock.Anything, mock.Anything).
		Run(func(context.Context, []domain.Subscription) {
			m.Del(closing)
			cancel()
		}).
		Return(errors.New("redis down"))
	repo.EXPECT().
		RemoveAll(mock.MatchedBy(func(ctx context.Context) bool { return ctx.Err() == nil }), mock.Anything).
		Return(nil)

	assert.Error(t, sut.Refresh(ctx))
}

func TestRefresh_NoSubscriptions_SkipsRepository(t *testing.T) {
	sut, repo, _ := newPresenceUsecase(t, time.Hour)

	require.NoError(t, sut.Refresh(context.Background()))
	repo.AssertNotCalled(t, "Refresh", mock.Anything, mock.Anything)
}

// Run은 주기마다 갱신하고 ctx가 취소되면 끝난다.
func TestRun_RefreshesUntilCanceled(t *testing.T) {
	sut, repo, m := newPresenceUsecase(t, 10*time.Millisecond)
	m.Add(7, "phone")

	refreshed := make(chan struct{}, 1)
	repo.EXPECT().Refresh(mock.Anything, mock.Anything).
		Run(func(context.Context, []domain.Subscription) {
			select {
			case refreshed <- struct{}{}:
			default:
			}
		}).
		Return(nil)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		sut.Run(ctx)
		close(done)
	}()

	select {
	case <-refreshed:
	case <-time.After(time.Second):
		t.Fatal("갱신이 일어나지 않았다")
	}

	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("ctx 취소 후 Run이 끝나지 않았다")
	}
}

func TestLeaveAll_RemovesGiven(t *testing.T) {
	sut, repo, _ := newPresenceUsecase(t, time.Hour)
	subscriptions := []domain.Subscription{{ID: "sub-1", UserID: 7}}
	repo.EXPECT().RemoveAll(mock.Anything, subscriptions).Return(nil)

	sut.LeaveAll(context.Background(), subscriptions)
}

func TestOnlineElsewhere_DelegatesToRepository(t *testing.T) {
	sut, repo, _ := newPresenceUsecase(t, time.Hour)
	repo.EXPECT().OnlineElsewhere(mock.Anything, []int64{7}).Return(map[int64]struct{}{7: {}}, nil)

	online, err := sut.OnlineElsewhere(context.Background(), []int64{7})

	require.NoError(t, err)
	assert.Equal(t, map[int64]struct{}{7: {}}, online)
}
