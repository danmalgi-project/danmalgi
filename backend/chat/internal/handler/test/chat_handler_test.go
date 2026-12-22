package test

import (
	"context"
	"testing"

	"github.com/danmalgi-project/danmalgi-chat-server/internal/domain"
	"github.com/danmalgi-project/danmalgi-chat-server/internal/handler"
	"github.com/danmalgi-project/danmalgi-chat-server/internal/server/middleware"
	"github.com/danmalgi-project/danmalgi-chat-server/internal/usecase/mocks"
	"github.com/danmalgi-project/danmalgi-chat-server/pkg/collections"
	chatv1 "github.com/danmalgi-project/danmalgi-chat-server/pkg/gen/public/chat/v1"
	"github.com/pkg/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/emptypb"
)

func ctxWithUser(user domain.User) context.Context {
	return context.WithValue(context.Background(), middleware.USER{}, user)
}

// --- SendMessage ---

func TestSendMessage_Success(t *testing.T) {
	mockChat := mocks.NewMockChatUsecaser(t)
	h := handler.NewChatHandler(mockChat)

	user := domain.User{ID: 1, Name: "tester"}
	ctx := ctxWithUser(user)

	mockChat.EXPECT().
		SendMessage(ctx, &user, int64(100), []byte(nil), "hello").
		Return(nil)

	resp, err := h.SendMessage(ctx, &chatv1.SendMessageRequest{
		ChannelId: 100,
		Content:   "hello",
	})

	require.NoError(t, err)
	assert.Equal(t, &emptypb.Empty{}, resp)
}

func TestSendMessage_UsecaseError(t *testing.T) {
	mockChat := mocks.NewMockChatUsecaser(t)
	h := handler.NewChatHandler(mockChat)

	user := domain.User{ID: 1}
	ctx := ctxWithUser(user)
	usecaseErr := errors.New("send failed")

	mockChat.EXPECT().
		SendMessage(mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
		Return(usecaseErr)

	_, err := h.SendMessage(ctx, &chatv1.SendMessageRequest{ChannelId: 100})

	require.Error(t, err)
	assert.Equal(t, usecaseErr, err)
}

// --- GetPreviousMessages ---

func TestGetPreviousMessages_Success(t *testing.T) {
	mockChat := mocks.NewMockChatUsecaser(t)
	h := handler.NewChatHandler(mockChat)

	user := domain.User{ID: 1}
	ctx := ctxWithUser(user)
	emptyMap := collections.NewOrderedMap[*domain.DirectMessage, *domain.User]()

	mockChat.EXPECT().
		GetPreviousMessages(ctx, int64(100), (*int64)(nil), int32(10)).
		Return(emptyMap, nil)

	resp, err := h.GetPreviousMessages(ctx, &chatv1.GetPreviousMessagesRequest{
		ChannelId: 100,
		Limit:     10,
	})

	require.NoError(t, err)
	assert.Empty(t, resp.Messages)
}

// --- ModifyMessage ---

func TestModifyMessage_Success(t *testing.T) {
	mockChat := mocks.NewMockChatUsecaser(t)
	h := handler.NewChatHandler(mockChat)

	user := domain.User{ID: 1}
	ctx := ctxWithUser(user)

	mockChat.EXPECT().
		ModifyMessage(ctx, &user, int64(100), int64(5), "updated").
		Return(nil)

	resp, err := h.ModifyMessage(ctx, &chatv1.ModifyMessageRequest{
		ChannelId: 100,
		MessageId: 5,
		Content:   "updated",
	})

	require.NoError(t, err)
	assert.Equal(t, &emptypb.Empty{}, resp)
}

// --- DeleteMessage ---

func TestDeleteMessage_Success(t *testing.T) {
	mockChat := mocks.NewMockChatUsecaser(t)
	h := handler.NewChatHandler(mockChat)

	user := domain.User{ID: 1}
	ctx := ctxWithUser(user)

	mockChat.EXPECT().
		DeleteMessage(ctx, int64(1), int64(100), int64(5)).
		Return(nil)

	resp, err := h.DeleteMessage(ctx, &chatv1.DeleteMessageRequest{
		ChannelId: 100,
		MessageId: 5,
	})

	require.NoError(t, err)
	assert.Equal(t, &emptypb.Empty{}, resp)
}

// --- ReceiveMessage ---

const testDeviceID = "test-device"

func ctxWithUserAndDevice(user domain.User, deviceID string) context.Context {
	return context.WithValue(ctxWithUser(user), middleware.DID{}, deviceID)
}

// fakeReceiveStream은 ReceiveMessage 서버 스트림의 테스트 대역이다.
type fakeReceiveStream struct {
	grpc.ServerStream
	ctx     context.Context
	sent    []*chatv1.ReceiveMessageResponse
	sendErr error
}

func (s *fakeReceiveStream) Context() context.Context { return s.ctx }

func (s *fakeReceiveStream) Send(response *chatv1.ReceiveMessageResponse) error {
	if s.sendErr != nil {
		return s.sendErr
	}
	s.sent = append(s.sent, response)
	return nil
}

func newSubscription(user domain.User, messages ...domain.Message) *domain.Subscription {
	ch := make(chan domain.Message, len(messages))
	for _, m := range messages {
		ch <- m
	}
	close(ch)
	return &domain.Subscription{ID: "sub-1", UserID: user.ID, DeviceID: testDeviceID, Messages: ch}
}

// (userID, deviceID)로만 구독한다.
// 받은 메시지는 모두 전달하고, 큐가 닫히면 정상 종료하며 구독을 해제한다.
func TestReceiveMessage_ForwardsAllChannelsUntilQueueClosed(t *testing.T) {
	mockChat := mocks.NewMockChatUsecaser(t)
	h := handler.NewChatHandler(mockChat)

	user := domain.User{ID: 1}
	stream := &fakeReceiveStream{ctx: ctxWithUserAndDevice(user, testDeviceID)}
	subscription := newSubscription(user,
		domain.Message{ChannelId: 10, MessageId: 1, Content: "from-10", User: domain.User{ID: 2}},
		domain.Message{ChannelId: 20, MessageId: 2, Content: "from-20", User: user},
	)

	mockChat.EXPECT().Subscribe(int64(1), testDeviceID).Return(subscription).Once()
	mockChat.EXPECT().Unsubscribe(subscription).Return().Once()

	err := h.ReceiveMessage(&chatv1.ReceiveMessageRequest{}, stream)

	require.NoError(t, err)
	require.Len(t, stream.sent, 2)
	assert.Equal(t, int64(10), stream.sent[0].Message.ChannelId)
	assert.False(t, stream.sent[0].Message.IsAuthor)
	assert.Equal(t, int64(20), stream.sent[1].Message.ChannelId)
	assert.True(t, stream.sent[1].Message.IsAuthor)
}

// 클라이언트가 끊기면(ctx 취소) 에러를 돌려주고 구독을 해제한다.
func TestReceiveMessage_ContextCanceled_Unsubscribes(t *testing.T) {
	mockChat := mocks.NewMockChatUsecaser(t)
	h := handler.NewChatHandler(mockChat)

	user := domain.User{ID: 1}
	ctx, cancel := context.WithCancel(ctxWithUserAndDevice(user, testDeviceID))
	cancel()
	stream := &fakeReceiveStream{ctx: ctx}
	subscription := &domain.Subscription{ID: "sub-1", UserID: 1, DeviceID: testDeviceID, Messages: make(chan domain.Message)}

	mockChat.EXPECT().Subscribe(int64(1), testDeviceID).Return(subscription).Once()
	mockChat.EXPECT().Unsubscribe(subscription).Return().Once()

	err := h.ReceiveMessage(&chatv1.ReceiveMessageRequest{}, stream)

	require.ErrorIs(t, err, context.Canceled)
	assert.Empty(t, stream.sent)
}

// Send 실패 시 에러를 돌려주고 구독을 해제한다.
func TestReceiveMessage_SendFailed_Unsubscribes(t *testing.T) {
	mockChat := mocks.NewMockChatUsecaser(t)
	h := handler.NewChatHandler(mockChat)

	user := domain.User{ID: 1}
	sendErr := errors.New("send failed")
	stream := &fakeReceiveStream{ctx: ctxWithUserAndDevice(user, testDeviceID), sendErr: sendErr}
	subscription := newSubscription(user, domain.Message{ChannelId: 10, MessageId: 1})

	mockChat.EXPECT().Subscribe(int64(1), testDeviceID).Return(subscription).Once()
	mockChat.EXPECT().Unsubscribe(subscription).Return().Once()

	err := h.ReceiveMessage(&chatv1.ReceiveMessageRequest{}, stream)

	require.ErrorIs(t, err, sendErr)
}

// --- MarkAsRead ---

func TestMarkAsRead_PassesContextUserID(t *testing.T) {
	mockChat := mocks.NewMockChatUsecaser(t)
	h := handler.NewChatHandler(mockChat)

	ctx := context.WithValue(context.Background(), middleware.UID{}, int64(7))

	mockChat.EXPECT().
		MarkAsRead(ctx, int64(7), int64(100), int64(5)).
		Return(nil)

	resp, err := h.MarkAsRead(ctx, &chatv1.MarkAsReadRequest{
		ChannelId: 100,
		MessageId: 5,
	})

	require.NoError(t, err)
	assert.Equal(t, &emptypb.Empty{}, resp)
}

func TestMarkAsRead_UsecaseError(t *testing.T) {
	mockChat := mocks.NewMockChatUsecaser(t)
	h := handler.NewChatHandler(mockChat)

	ctx := context.WithValue(context.Background(), middleware.UID{}, int64(7))

	mockChat.EXPECT().
		MarkAsRead(ctx, int64(7), int64(100), int64(5)).
		Return(errors.New("boom"))

	resp, err := h.MarkAsRead(ctx, &chatv1.MarkAsReadRequest{ChannelId: 100, MessageId: 5})

	require.Error(t, err)
	assert.Nil(t, resp)
}
