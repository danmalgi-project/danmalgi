package repository

import (
	"time"

	"github.com/danmalgi-project/danmalgi-chat-server/internal/r2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"go.uber.org/fx"
)

// PresenceTTL은 Redis presence 멤버의 수명이다. 갱신 주기(usecase.PresenceRefreshInterval)는 이것의 1/3이다.
const PresenceTTL = 60 * time.Second

var Module fx.Option = fx.Provide(
	fx.Annotate(NewDirectMessageRepository, fx.As(new(DirectMessageRepository))),
	fx.Annotate(NewReadCursorRepository, fx.As(new(ReadCursorRepository))),
	fx.Annotate(func(client *r2.Client) Uploader { return client }, fx.As(new(Uploader))),
	fx.Annotate(NewFileRepository, fx.As(new(FileRepository))),
	// instanceID는 프로세스마다 새로 만든다. 재기동한 자신도 이전 프로세스의 멤버를 "다른 인스턴스"로 본다.
	fx.Annotate(
		func(client *redis.Client) *PresenceRepositoryImpl {
			return NewPresenceRepository(client, uuid.NewString(), PresenceTTL, time.Now)
		},
		fx.As(new(PresenceRepository)),
	),
)
