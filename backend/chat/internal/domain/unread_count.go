package domain

import (
	"time"
)

// UnreadCountQuery 는 채널별 안 읽은 메시지 수 조회 조건이다.
// JoinedAt 이 있으면 그 시각 이전 메시지는 세지 않는다.
type UnreadCountQuery struct {
	ChannelID int64
	JoinedAt  *time.Time
}

// ChannelUnreadCount 는 채널별 안 읽은 메시지 수 배치 조회 결과다.
// Count 는 상한까지만 센다. 상한과 같으면 실제 수는 상한 이상이다.
type ChannelUnreadCount struct {
	ChannelID int64
	Count     int32
}
