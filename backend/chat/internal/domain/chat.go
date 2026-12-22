package domain

import (
	"time"
)

type Message struct {
	ChannelId, MessageId int64
	Content, Filepath    string
	ContentType          string
	User                 User
	CreatedAt, UpdatedAt time.Time
	Status               int32
}

// Subscription은 한 기기의 ReceiveMessage 스트림 구독이다.
// 유저가 속한 모든 채널의 메시지가 Messages로 들어오며,
// 같은 기기가 다시 구독하거나 서버가 종료되면 Messages가 닫힌다.
type Subscription struct {
	ID       string
	UserID   int64
	DeviceID string
	Messages <-chan Message
}
