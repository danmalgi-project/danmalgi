package test

import (
	"context"
	"testing"
	"time"

	"github.com/danmalgi-project/danmalgi-chat-server/internal/domain"
	"github.com/danmalgi-project/danmalgi-chat-server/internal/handler"
	"github.com/danmalgi-project/danmalgi-chat-server/internal/usecase/mocks"
	chat_storev1 "github.com/danmalgi-project/danmalgi-chat-server/pkg/gen/private/chat_store/v1"
	"github.com/pkg/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestGetLastMessages_Success(t *testing.T) {
	mockUC := mocks.NewMockChatStoreUsecase(t)
	h := handler.NewChatStoreHandler(mockUC)

	now := time.Now()
	channelIDs := []int64{1, 2}
	ucResult := []*domain.ChannelLastMessage{
		{ChannelID: 1, MessageID: 10, Content: "hi-1", SenderID: 11, CreatedAt: now},
		{ChannelID: 2, MessageID: 20, Content: "hi-2", SenderID: 22, CreatedAt: now},
	}

	mockUC.EXPECT().GetLastMessages(mock.Anything, channelIDs).Return(ucResult, nil)

	resp, err := h.GetLastMessages(context.Background(), &chat_storev1.GetLastMessagesRequest{ChannelIds: channelIDs})
	require.NoError(t, err)
	require.Len(t, resp.LastMessages, 2)

	first := resp.LastMessages[0]
	assert.Equal(t, int64(1), first.ChannelId)
	assert.Equal(t, int64(10), first.MessageId)
	assert.Equal(t, "hi-1", first.Content)
	assert.Equal(t, int64(11), first.SenderId)
	require.NotNil(t, first.CreatedAt)
	assert.Equal(t, now.Unix(), first.CreatedAt.AsTime().Unix())
}

func TestGetLastMessages_Empty(t *testing.T) {
	mockUC := mocks.NewMockChatStoreUsecase(t)
	h := handler.NewChatStoreHandler(mockUC)

	mockUC.EXPECT().GetLastMessages(mock.Anything, mock.Anything).Return([]*domain.ChannelLastMessage{}, nil)

	resp, err := h.GetLastMessages(context.Background(), &chat_storev1.GetLastMessagesRequest{ChannelIds: []int64{1}})
	require.NoError(t, err)
	assert.Empty(t, resp.LastMessages)
}

func TestGetLastMessages_UsecaseError(t *testing.T) {
	mockUC := mocks.NewMockChatStoreUsecase(t)
	h := handler.NewChatStoreHandler(mockUC)

	ucErr := errors.New("usecase failed")
	mockUC.EXPECT().GetLastMessages(mock.Anything, mock.Anything).Return(nil, ucErr)

	_, err := h.GetLastMessages(context.Background(), &chat_storev1.GetLastMessagesRequest{ChannelIds: []int64{1}})
	require.Error(t, err)
	assert.Equal(t, ucErr, err)
}

func TestGetUnreadCounts_Success(t *testing.T) {
	mockUC := mocks.NewMockChatStoreUsecase(t)
	h := handler.NewChatStoreHandler(mockUC)

	mockUC.EXPECT().
		GetUnreadCounts(mock.Anything, int64(7), []domain.UnreadCountQuery{{ChannelID: 1}, {ChannelID: 2}}).
		Return([]*domain.ChannelUnreadCount{
			{ChannelID: 1, Count: 3},
			{ChannelID: 2, Count: 100},
		}, nil)

	resp, err := h.GetUnreadCounts(context.Background(), &chat_storev1.GetUnreadCountsRequest{
		UserId:   7,
		Channels: []*chat_storev1.UnreadCountQuery{{ChannelId: 1}, {ChannelId: 2}},
	})
	require.NoError(t, err)
	require.Len(t, resp.UnreadCounts, 2)
	assert.Equal(t, int32(3), resp.UnreadCounts[0].Count)
	assert.Equal(t, int32(100), resp.UnreadCounts[1].Count)
}

func TestGetUnreadCounts_UsecaseError(t *testing.T) {
	mockUC := mocks.NewMockChatStoreUsecase(t)
	h := handler.NewChatStoreHandler(mockUC)

	mockUC.EXPECT().GetUnreadCounts(mock.Anything, int64(7), mock.Anything).Return(nil, errors.New("boom"))

	resp, err := h.GetUnreadCounts(context.Background(), &chat_storev1.GetUnreadCountsRequest{UserId: 7})
	require.Error(t, err)
	assert.Nil(t, resp)
}
