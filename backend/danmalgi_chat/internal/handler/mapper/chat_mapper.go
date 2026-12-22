package mapper

import (
	"strconv"

	"github.com/danmalgi-project/danmalgi-chat-server/internal/domain"
	chatv1 "github.com/danmalgi-project/danmalgi-chat-server/pkg/gen/public/chat/v1"
	userv1 "github.com/danmalgi-project/danmalgi-chat-server/pkg/gen/public/user/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func MappingReceiveMessageResponse(message domain.Message, userID int64) *chatv1.ReceiveMessageResponse {
	return &chatv1.ReceiveMessageResponse{
		Message: &chatv1.Message{
			ChannelId: message.ChannelId,
			Id:        message.MessageId,
			Content:   message.Content,
			// Filepath는 usecase에서 발급한 presigned URL이다.
			File: message.Filepath,
			User: &userv1.User{
				Id:              message.User.ID,
				Name:            message.User.Name,
				Tag:             message.User.Tag,
				Email:           message.User.Email,
				Status:          userv1.UserStatus(message.User.Status),
				ProfileImageUrl: message.User.ProfileImageUrl,
			},
			CreatedAt: timestamppb.New(message.CreatedAt),
			UpdatedAt: timestamppb.New(message.UpdatedAt),
			IsAuthor:  message.User.ID == userID,
		},
		Status: chatv1.MessageStatus(message.Status),
	}
}

func MappingGetPreviousMessagesResponse(directMessage *domain.DirectMessage, messageOwner *domain.User, user *domain.User) *chatv1.Message {
	dmUserID, _ := strconv.ParseInt(directMessage.UserID, 10, 64)
	return &chatv1.Message{
		ChannelId: directMessage.ChannelID,
		Id:        directMessage.ID,
		Content:   directMessage.Content,
		File:      directMessage.Filepath,
		User: &userv1.User{
			Id:              messageOwner.ID,
			Name:            messageOwner.Name,
			Tag:             messageOwner.Tag,
			Email:           messageOwner.Email,
			Status:          userv1.UserStatus(messageOwner.Status),
			ProfileImageUrl: messageOwner.ProfileImageUrl,
		},
		CreatedAt: timestamppb.New(directMessage.CreatedAt),
		UpdatedAt: timestamppb.New(directMessage.UpdatedAt),
		IsAuthor:  user.ID == dmUserID,
	}
}
