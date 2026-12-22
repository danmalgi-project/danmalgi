package handler

import (
	"context"

	"github.com/danmalgi-project/danmalgi-chat-server/internal/handler/mapper"
	"github.com/danmalgi-project/danmalgi-chat-server/internal/usecase"
	chat_storev1 "github.com/danmalgi-project/danmalgi-chat-server/pkg/gen/private/chat_store/v1"
)

// ChatStoreHandler 는 backend(gRPC client) 가 호출하는 서버 간 private API 를 구현한다.
// 이 서비스 메서드는 사용자 JWT 가 아닌 서비스 JWT 로 인가되므로 user 미들웨어 값을 참조하지 않는다.
type ChatStoreHandler struct {
	chat_storev1.UnimplementedChatStoreServiceServer
	chatStoreUsecase usecase.ChatStoreUsecase
}

func NewChatStoreHandler(chatStoreUsecase usecase.ChatStoreUsecase) *ChatStoreHandler {
	return &ChatStoreHandler{
		chatStoreUsecase: chatStoreUsecase,
	}
}

func (h *ChatStoreHandler) GetLastMessages(ctx context.Context, request *chat_storev1.GetLastMessagesRequest) (*chat_storev1.GetLastMessagesResponse, error) {
	messages, err := h.chatStoreUsecase.GetLastMessages(ctx, request.GetChannelIds())
	if err != nil {
		return nil, err
	}

	return &chat_storev1.GetLastMessagesResponse{
		LastMessages: mapper.MappingChannelLastMessages(messages),
	}, nil
}

func (h *ChatStoreHandler) GetUnreadCounts(ctx context.Context, request *chat_storev1.GetUnreadCountsRequest) (*chat_storev1.GetUnreadCountsResponse, error) {
	counts, err := h.chatStoreUsecase.GetUnreadCounts(ctx, request.GetUserId(), mapper.MappingUnreadCountQueries(request.GetChannels()))
	if err != nil {
		return nil, err
	}

	return &chat_storev1.GetUnreadCountsResponse{
		UnreadCounts: mapper.MappingChannelUnreadCounts(counts),
	}, nil
}
