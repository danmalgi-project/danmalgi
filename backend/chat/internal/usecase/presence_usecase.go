package usecase

import (
	"context"
	"log"
	"time"

	"github.com/danmalgi-project/danmalgi-chat-server/internal/domain"
	"github.com/danmalgi-project/danmalgi-chat-server/internal/manager"
	"github.com/danmalgi-project/danmalgi-chat-server/internal/repository"
)

// PresenceRefreshInterval은 Redis presence 갱신 주기다. TTL(repository.PresenceTTL)의 1/3이라 두 번 실패해도 만료되지 않는다.
const PresenceRefreshInterval = repository.PresenceTTL / 3

// presenceWriteTimeout은 Join/Leave의 Redis 호출 상한이다. 스트림 연결·해제를 오래 막지 않기 위해서다.
const presenceWriteTimeout = time.Second

// PresenceUsecase는 스트림 접속 상태를 Redis에 기록하고, 다른 인스턴스에 접속한 유저를 조회한다.
// 메시지 전달과 이 인스턴스 접속분의 FCM 판정은 여전히 전달 큐(manager)만 본다.
//
// Redis 기록 실패는 스트림을 막지 않는다. 로그만 남기며, 결과는 "다른 인스턴스가 FCM을 보냄"이라 안전한 쪽이다.
type PresenceUsecase interface {
	Join(subscription *domain.Subscription)
	Leave(subscription *domain.Subscription)
	// Run은 ctx가 취소될 때까지 주기적으로 Refresh한다.
	Run(ctx context.Context)
	// Refresh는 전달 큐에 실제로 열린 구독을 Redis에 다시 넣는다.
	Refresh(ctx context.Context) error
	LeaveAll(ctx context.Context, subscriptions []domain.Subscription)
	OnlineElsewhere(ctx context.Context, userIDs []int64) (map[int64]struct{}, error)
}

type PresenceUsecaseImpl struct {
	presenceRepository  repository.PresenceRepository
	messageQueueManager *manager.MessageQueueManager
	refreshInterval     time.Duration
}

func NewPresenceUsecase(
	presenceRepository repository.PresenceRepository,
	messageQueueManager *manager.MessageQueueManager,
	refreshInterval time.Duration,
) *PresenceUsecaseImpl {
	return &PresenceUsecaseImpl{
		presenceRepository:  presenceRepository,
		messageQueueManager: messageQueueManager,
		refreshInterval:     refreshInterval,
	}
}

// Join은 스트림의 요청 ctx와 무관하게 짧은 타임아웃으로 기록한다.
func (p *PresenceUsecaseImpl) Join(subscription *domain.Subscription) {
	ctx, cancel := context.WithTimeout(context.Background(), presenceWriteTimeout)
	defer cancel()

	if err := p.presenceRepository.Add(ctx, subscription.UserID, subscription.ID); err != nil {
		log.Printf("presence join failed: user=%d subscription=%s: %v", subscription.UserID, subscription.ID, err)
	}
}

// Leave는 스트림 ctx가 이미 취소된 defer에서 불리므로 분리된 ctx를 쓴다.
func (p *PresenceUsecaseImpl) Leave(subscription *domain.Subscription) {
	ctx, cancel := context.WithTimeout(context.Background(), presenceWriteTimeout)
	defer cancel()

	if err := p.presenceRepository.Remove(ctx, subscription.UserID, subscription.ID); err != nil {
		log.Printf("presence leave failed: user=%d subscription=%s: %v", subscription.UserID, subscription.ID, err)
	}
}

func (p *PresenceUsecaseImpl) Run(ctx context.Context) {
	ticker := time.NewTicker(p.refreshInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := p.Refresh(ctx); err != nil {
				log.Printf("presence refresh failed: %v", err)
			}
		}
	}
}

// Refresh는 열린 구독을 Redis에 다시 넣는다. Join이 실패했거나 Redis 장애로 키가 만료된 구독도 여기서 복구된다.
//
// 스냅샷을 뜬 뒤 넣는 사이에 해제된 구독은 Leave의 ZREM보다 이 ZADD가 늦게 도착해 되살아났을 수 있다.
// 그래서 넣은 뒤 큐를 다시 보고 사라진 구독을 지운다. 큐 해제(Del)가 Leave보다 먼저라서,
// 재확인 뒤에 해제된 구독은 Leave의 ZREM이 이 ZADD보다 늦어 스스로 지워진다.
func (p *PresenceUsecaseImpl) Refresh(ctx context.Context) error {
	subscriptions := p.messageQueueManager.Subscriptions()
	if len(subscriptions) == 0 {
		return nil
	}

	refreshErr := p.presenceRepository.Refresh(ctx, subscriptions)

	// 실패한 파이프라인도 일부 명령은 적용됐을 수 있으므로 에러와 무관하게 정리한다.
	// ctx가 취소된 직후일 수 있어 분리된 ctx를 쓴다.
	if closed := closedSince(subscriptions, p.messageQueueManager.Subscriptions()); len(closed) > 0 {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), presenceWriteTimeout)
		defer cancel()

		if err := p.presenceRepository.RemoveAll(cleanupCtx, closed); err != nil {
			log.Printf("presence refresh cleanup failed: %v", err)
		}
	}

	return refreshErr
}

// closedSince는 before에 있었지만 now에는 없는 구독을 돌려준다.
func closedSince(before, now []domain.Subscription) []domain.Subscription {
	open := make(map[string]struct{}, len(now))
	for _, s := range now {
		open[s.ID] = struct{}{}
	}

	closed := make([]domain.Subscription, 0)
	for _, s := range before {
		if _, ok := open[s.ID]; !ok {
			closed = append(closed, s)
		}
	}

	return closed
}

func (p *PresenceUsecaseImpl) LeaveAll(ctx context.Context, subscriptions []domain.Subscription) {
	if err := p.presenceRepository.RemoveAll(ctx, subscriptions); err != nil {
		log.Printf("presence leave all failed: %v", err)
	}
}

func (p *PresenceUsecaseImpl) OnlineElsewhere(ctx context.Context, userIDs []int64) (map[int64]struct{}, error) {
	return p.presenceRepository.OnlineElsewhere(ctx, userIDs)
}
