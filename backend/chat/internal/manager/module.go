package manager

import "go.uber.org/fx"

// MessageQueueManager는 프로세스 전체에서 하나만 있어야 한다.
// chat usecase(전달)와 server(종료 시 CloseAll)가 같은 인스턴스를 공유한다.
var Module fx.Option = fx.Provide(NewMessageQueueManager)
