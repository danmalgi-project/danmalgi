package mapper

import (
	"time"

	"github.com/danmalgi-project/danmalgi-chat-server/internal/domain"
	chat_storev1 "github.com/danmalgi-project/danmalgi-chat-server/pkg/gen/private/chat_store/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func MappingChannelLastMessage(m *domain.ChannelLastMessage) *chat_storev1.ChannelLastMessage {
	return &chat_storev1.ChannelLastMessage{
		ChannelId: m.ChannelID,
		MessageId: m.MessageID,
		Content:   m.Content,
		SenderId:  m.SenderID,
		CreatedAt: timestamppb.New(m.CreatedAt),
	}
}

func MappingChannelLastMessages(messages []*domain.ChannelLastMessage) []*chat_storev1.ChannelLastMessage {
	result := make([]*chat_storev1.ChannelLastMessage, 0, len(messages))
	for _, m := range messages {
		result = append(result, MappingChannelLastMessage(m))
	}
	return result
}

// MappingUnreadCountQueries 는 joined_at 이 없으면 JoinedAt 을 nil 로 둔다.
func MappingUnreadCountQueries(queries []*chat_storev1.UnreadCountQuery) []domain.UnreadCountQuery {
	result := make([]domain.UnreadCountQuery, 0, len(queries))
	for _, q := range queries {
		var joinedAt *time.Time
		if q.GetJoinedAt() != nil {
			t := q.GetJoinedAt().AsTime()
			joinedAt = &t
		}
		result = append(result, domain.UnreadCountQuery{
			ChannelID: q.GetChannelId(),
			JoinedAt:  joinedAt,
		})
	}
	return result
}

func MappingChannelUnreadCounts(counts []*domain.ChannelUnreadCount) []*chat_storev1.ChannelUnreadCount {
	result := make([]*chat_storev1.ChannelUnreadCount, 0, len(counts))
	for _, c := range counts {
		result = append(result, &chat_storev1.ChannelUnreadCount{
			ChannelId: c.ChannelID,
			Count:     c.Count,
		})
	}
	return result
}
