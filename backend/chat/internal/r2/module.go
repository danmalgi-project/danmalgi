package r2

import "go.uber.org/fx"

var Module fx.Option = fx.Provide(NewClient)
