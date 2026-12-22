package handler

import (
	"context"

	"github.com/danmalgi-project/danmalgi-chat-server/internal/domain"
	"github.com/danmalgi-project/danmalgi-chat-server/internal/handler/mapper"
	"github.com/danmalgi-project/danmalgi-chat-server/internal/server/middleware"
	"github.com/danmalgi-project/danmalgi-chat-server/internal/usecase"
	chatv1 "github.com/danmalgi-project/danmalgi-chat-server/pkg/gen/public/chat/v1"
	"github.com/pkg/errors"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/emptypb"
)

type ChatHandler struct {
	chatv1.UnimplementedChatServiceServer
	chatUsecase usecase.ChatUsecase
}

func NewChatHandler(chatUsecase usecase.ChatUsecase) *ChatHandler {
	return &ChatHandler{
		chatUsecase: chatUsecase,
	}
}

func (c *ChatHandler) SendMessage(ctx context.Context, request *chatv1.SendMessageRequest) (*emptypb.Empty, error) {
	user, _ := middleware.GetUser(ctx)

	if err := c.chatUsecase.SendMessage(ctx, user, request.ChannelId, request.File, request.Content); err != nil {
		return nil, err
	}

	return &emptypb.Empty{}, nil
}

func (c *ChatHandler) ReceiveMessage(request *chatv1.ReceiveMessageRequest, stream grpc.ServerStreamingServer[chatv1.ReceiveMessageResponse]) error {
	ctx := stream.Context()

	user, _ := middleware.GetUser(ctx)
	deviceID, _ := middleware.GetDeviceID(ctx)

	// 스트림은 기기당 하나이며 유저가 속한 모든 채널의 메시지를 받는다.
	subscription := c.chatUsecase.Subscribe(user.ID, deviceID)
	defer c.chatUsecase.Unsubscribe(subscription)

	for {
		select {
		case <-ctx.Done():
			if ctx.Err() != nil {
				return errors.WithStack(ctx.Err())
			} else {
				return nil
			}
		// receive channel
		case message, ok := <-subscription.Messages:
			// 같은 기기의 새 스트림으로 교체됐거나, 큐가 가득 찼거나, 서버가 종료 중이다.
			if !ok {
				return nil
			}

			messageResponse := mapper.MappingReceiveMessageResponse(message, user.ID)

			// save data in cassandra
			if err := stream.Send(messageResponse); err != nil {
				return errors.WithStack(err)
			}
		}
	}
}

func (c *ChatHandler) GetPreviousMessages(ctx context.Context, request *chatv1.GetPreviousMessagesRequest) (*chatv1.GetPreviousMessagesResponse, error) {
	user, _ := middleware.GetUser(ctx)

	directMessageMap, err := c.chatUsecase.GetPreviousMessages(ctx, request.ChannelId, request.MessageId, request.Limit)
	if err != nil {
		return nil, err
	}

	messages := make([]*chatv1.Message, 0, directMessageMap.Len())
	directMessageMap.ForEach(func(key *domain.DirectMessage, value *domain.User) {
		message := mapper.MappingGetPreviousMessagesResponse(key, value, user)
		messages = append(messages, message)
	})

	return &chatv1.GetPreviousMessagesResponse{
		Messages: messages,
	}, nil
}

// 본인 메시지만 수정은 client에서 처리
func (c *ChatHandler) ModifyMessage(ctx context.Context, request *chatv1.ModifyMessageRequest) (*emptypb.Empty, error) {
	user, _ := middleware.GetUser(ctx)

	if err := c.chatUsecase.ModifyMessage(ctx, user, request.ChannelId, request.MessageId, request.Content); err != nil {
		return nil, err
	}

	return &emptypb.Empty{}, nil
}

func (c *ChatHandler) DeleteMessage(ctx context.Context, request *chatv1.DeleteMessageRequest) (*emptypb.Empty, error) {
	user, _ := middleware.GetUser(ctx)

	// 메시지 삭제
	if err := c.chatUsecase.DeleteMessage(ctx, user.ID, request.ChannelId, request.MessageId); err != nil {
		return nil, err
	}

	return &emptypb.Empty{}, nil
}

func (c *ChatHandler) MarkAsRead(ctx context.Context, request *chatv1.MarkAsReadRequest) (*emptypb.Empty, error) {
	userID, _ := middleware.GetUserID(ctx)

	if err := c.chatUsecase.MarkAsRead(ctx, userID, request.ChannelId, request.MessageId); err != nil {
		return nil, err
	}

	return &emptypb.Empty{}, nil
}
