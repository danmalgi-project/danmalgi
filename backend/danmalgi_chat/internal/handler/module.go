package handler

import (
	"go.uber.org/fx"
)

var Module fx.Option = fx.Options(
	fx.Provide(NewChatHandler),
	fx.Provide(NewChatStoreHandler),
)
