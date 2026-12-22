package server

import "go.uber.org/fx"

var Module fx.Option = fx.Options(
	fx.Provide(NewGrpc),
	fx.Invoke(RegisterHook),
)
