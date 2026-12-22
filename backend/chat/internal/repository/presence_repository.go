package repository

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/danmalgi-project/danmalgi-chat-server/internal/domain"
	"github.com/redis/go-redis/v9"
)

// PresenceRepository는 스트림 접속 상태를 Redis에 기록한다. 다른 인스턴스의 FCM 판정에만 쓴다.
//
// 키: presence:user:{userID} (ZSET)
// 멤버: {instanceID}:{subscriptionID}, score: 만료 시각(unix ms)
//
// 멤버가 구독 ID라서 같은 기기가 재연결해도 이전 스트림의 늦은 Remove는 자기 멤버만 지운다.
// 필드별 만료는 score로 대신하므로 HEXPIRE(Redis 7.4)가 필요 없다.
type PresenceRepository interface {
	Add(ctx context.Context, userID int64, subscriptionID string) error
	Remove(ctx context.Context, userID int64, subscriptionID string) error
	// Refresh는 멤버의 만료를 늘리고, 없으면 다시 넣는다(ZADD).
	// Redis 장애로 Add가 실패했거나 키가 만료된 구독도 복구된다.
	// Remove된 구독을 되살릴 수 있으므로, 호출자가 넣는 동안 해제된 구독을 다시 지워야 한다. (usecase.PresenceUsecase.Refresh)
	Refresh(ctx context.Context, subscriptions []domain.Subscription) error
	RemoveAll(ctx context.Context, subscriptions []domain.Subscription) error
	// OnlineElsewhere는 userIDs 중 다른 인스턴스에 살아 있는 구독이 있는 유저를 돌려준다.
	// 자기 인스턴스의 멤버는 무시한다. 이 인스턴스의 접속 여부는 전달 큐만으로 판정한다.
	OnlineElsewhere(ctx context.Context, userIDs []int64) (map[int64]struct{}, error)
}

type PresenceRepositoryImpl struct {
	client     *redis.Client
	instanceID string
	ttl        time.Duration
	now        func() time.Time
}

func NewPresenceRepository(client *redis.Client, instanceID string, ttl time.Duration, now func() time.Time) *PresenceRepositoryImpl {
	return &PresenceRepositoryImpl{client: client, instanceID: instanceID, ttl: ttl, now: now}
}

func presenceKey(userID int64) string {
	return fmt.Sprintf("presence:user:%d", userID)
}

func (p *PresenceRepositoryImpl) member(subscriptionID string) string {
	return p.instanceID + ":" + subscriptionID
}

func (p *PresenceRepositoryImpl) expireAt() float64 {
	return float64(p.now().Add(p.ttl).UnixMilli())
}

func (p *PresenceRepositoryImpl) Add(ctx context.Context, userID int64, subscriptionID string) error {
	key := presenceKey(userID)

	pipe := p.client.Pipeline()
	pipe.ZRemRangeByScore(ctx, key, "-inf", strconv.FormatInt(p.now().UnixMilli(), 10))
	pipe.ZAdd(ctx, key, redis.Z{Score: p.expireAt(), Member: p.member(subscriptionID)})
	pipe.PExpire(ctx, key, p.ttl)
	_, err := pipe.Exec(ctx)
	return err
}

func (p *PresenceRepositoryImpl) Remove(ctx context.Context, userID int64, subscriptionID string) error {
	return p.client.ZRem(ctx, presenceKey(userID), p.member(subscriptionID)).Err()
}

func (p *PresenceRepositoryImpl) Refresh(ctx context.Context, subscriptions []domain.Subscription) error {
	if len(subscriptions) == 0 {
		return nil
	}

	expireAt := p.expireAt()
	pipe := p.client.Pipeline()
	for _, s := range subscriptions {
		key := presenceKey(s.UserID)
		pipe.ZAdd(ctx, key, redis.Z{Score: expireAt, Member: p.member(s.ID)})
		pipe.PExpire(ctx, key, p.ttl)
	}
	_, err := pipe.Exec(ctx)
	return err
}

func (p *PresenceRepositoryImpl) RemoveAll(ctx context.Context, subscriptions []domain.Subscription) error {
	if len(subscriptions) == 0 {
		return nil
	}

	pipe := p.client.Pipeline()
	for _, s := range subscriptions {
		pipe.ZRem(ctx, presenceKey(s.UserID), p.member(s.ID))
	}
	_, err := pipe.Exec(ctx)
	return err
}

func (p *PresenceRepositoryImpl) OnlineElsewhere(ctx context.Context, userIDs []int64) (map[int64]struct{}, error) {
	online := make(map[int64]struct{})
	if len(userIDs) == 0 {
		return online, nil
	}

	rangeBy := &redis.ZRangeBy{Min: "(" + strconv.FormatInt(p.now().UnixMilli(), 10), Max: "+inf"}
	ownPrefix := p.instanceID + ":"

	pipe := p.client.Pipeline()
	cmds := make([]*redis.StringSliceCmd, len(userIDs))
	for i, userID := range userIDs {
		cmds[i] = pipe.ZRangeByScore(ctx, presenceKey(userID), rangeBy)
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return nil, err
	}

	for i, cmd := range cmds {
		for _, m := range cmd.Val() {
			if !strings.HasPrefix(m, ownPrefix) {
				online[userIDs[i]] = struct{}{}
				break
			}
		}
	}

	return online, nil
}
