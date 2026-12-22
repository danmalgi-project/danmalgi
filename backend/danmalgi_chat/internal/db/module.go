package db

import "go.uber.org/fx"

var Module fx.Option = fx.Provide(NewCassandra)
