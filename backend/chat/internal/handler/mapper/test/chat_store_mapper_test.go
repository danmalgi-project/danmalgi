package test

import (
	"testing"
	"time"

	"github.com/danmalgi-project/danmalgi-chat-server/internal/domain"
	"github.com/danmalgi-project/danmalgi-chat-server/internal/handler/mapper"
	chat_storev1 "github.com/danmalgi-project/danmalgi-chat-server/pkg/gen/private/chat_store/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestMappingChannelLastMessage(t *testing.T) {
	now := time.Now()
	result := mapper.MappingChannelLastMessage(&domain.ChannelLastMessage{
		ChannelID: 1, MessageID: 10, Content: "hi", SenderID: 11, CreatedAt: now,
	})

	assert.Equal(t, int64(1), result.ChannelId)
	assert.Equal(t, int64(10), result.MessageId)
	assert.Equal(t, "hi", result.Content)
	assert.Equal(t, int64(11), result.SenderId)
	assert.True(t, now.Equal(result.CreatedAt.AsTime()))
}

func TestMappingChannelLastMessages(t *testing.T) {
	now := time.Now()
	result := mapper.MappingChannelLastMessages([]*domain.ChannelLastMessage{
		{ChannelID: 1, MessageID: 10, Content: "hi", SenderID: 11, CreatedAt: now},
	})

	require.Len(t, result, 1)
	assert.Equal(t, int64(1), result[0].ChannelId)
	assert.Equal(t, int64(10), result[0].MessageId)
	assert.Equal(t, "hi", result[0].Content)
	assert.Equal(t, int64(11), result[0].SenderId)
	assert.True(t, now.Equal(result[0].CreatedAt.AsTime()))
}

func TestMappingUnreadCountQueries_JoinedAtOptional(t *testing.T) {
	joinedAt := time.Now().Truncate(time.Millisecond)
	result := mapper.MappingUnreadCountQueries([]*chat_storev1.UnreadCountQuery{
		{ChannelId: 1},
		{ChannelId: 2, JoinedAt: timestamppb.New(joinedAt)},
	})

	require.Len(t, result, 2)
	assert.Equal(t, int64(1), result[0].ChannelID)
	assert.Nil(t, result[0].JoinedAt)
	assert.Equal(t, int64(2), result[1].ChannelID)
	require.NotNil(t, result[1].JoinedAt)
	assert.True(t, joinedAt.Equal(*result[1].JoinedAt))
}

func TestMappingChannelUnreadCounts(t *testing.T) {
	result := mapper.MappingChannelUnreadCounts([]*domain.ChannelUnreadCount{
		{ChannelID: 1, Count: 3},
		{ChannelID: 2, Count: 100},
	})

	require.Len(t, result, 2)
	assert.Equal(t, &chat_storev1.ChannelUnreadCount{ChannelId: 1, Count: 3}, result[0])
	assert.Equal(t, &chat_storev1.ChannelUnreadCount{ChannelId: 2, Count: 100}, result[1])
}
