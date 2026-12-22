package domain

import (
	"time"
)

// ChannelLastMessage 는 채널별 마지막 메시지 배치 조회 결과의 도메인 타입이다.
// Repository 의 DirectMessage(UserID string) 를 UseCase 에서 파싱하여
// SenderID(int64) 로 확정한 형태이다.
type ChannelLastMessage struct {
	ChannelID int64
	MessageID int64
	Content   string
	SenderID  int64
	CreatedAt time.Time
}
