package usecase

import (
	"firebase.google.com/go/v4/messaging"

	"github.com/danmalgi-project/danmalgi-chat-server/internal/manager"
	"github.com/danmalgi-project/danmalgi-chat-server/internal/repository"
	"go.uber.org/fx"
)

var Module fx.Option = fx.Provide(
	fx.Annotate(NewChatChatService, fx.As(new(ChatUsecase))),
	fx.Annotate(
		func(r repository.PresenceRepository, m *manager.MessageQueueManager) *PresenceUsecaseImpl {
			return NewPresenceUsecase(r, m, PresenceRefreshInterval)
		},
		fx.As(new(PresenceUsecase)),
	),
	fx.Annotate(NewChatStoreUsecase, fx.As(new(ChatStoreUsecase))),
	fx.Annotate(NewUserService, fx.As(new(UserUsecase))),
	fx.Annotate(NewPushUsecase, fx.As(new(PushUsecase))),
	func(client *messaging.Client) FcmSender { return client },
)
