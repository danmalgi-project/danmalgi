package test

import (
	"testing"
	"time"

	"github.com/danmalgi-project/danmalgi-chat-server/internal/domain"
	"github.com/danmalgi-project/danmalgi-chat-server/internal/handler/mapper"
	userv1 "github.com/danmalgi-project/danmalgi-chat-server/pkg/gen/public/user/v1"
	"github.com/stretchr/testify/assert"
)

func TestMappingReceiveMessageResponse_MapsAllUserFields(t *testing.T) {
	message := domain.Message{
		ChannelId: 1,
		MessageId: 100,
		Content:   "hello",
		User: domain.User{
			ID:              10,
			Name:            "Alice",
			Tag:             "0001",
			Email:           "alice@example.com",
			Status:          1,
			ProfileImageUrl: "https://cdn.example.com/alice.webp",
		},
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	resp := mapper.MappingReceiveMessageResponse(message, 10)
	user := resp.Message.User

	assert.Equal(t, int64(10), user.Id)
	assert.Equal(t, "Alice", user.Name)
	assert.Equal(t, "0001", user.Tag)
	assert.Equal(t, "alice@example.com", user.Email)
	assert.Equal(t, userv1.UserStatus(1), user.Status)
	assert.Equal(t, "https://cdn.example.com/alice.webp", user.ProfileImageUrl)
}

func TestMappingGetPreviousMessagesResponse_MapsAllUserFields(t *testing.T) {
	dm := &domain.DirectMessage{
		ChannelID: 1,
		ID:        200,
		UserID:    "10",
		Content:   "world",
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	messageOwner := &domain.User{
		ID:              10,
		Name:            "Bob",
		Tag:             "0002",
		Email:           "bob@example.com",
		Status:          1,
		ProfileImageUrl: "https://cdn.example.com/bob.webp",
	}
	viewer := &domain.User{ID: 10}

	resp := mapper.MappingGetPreviousMessagesResponse(dm, messageOwner, viewer)
	user := resp.User

	assert.Equal(t, int64(10), user.Id)
	assert.Equal(t, "Bob", user.Name)
	assert.Equal(t, "0002", user.Tag)
	assert.Equal(t, "bob@example.com", user.Email)
	assert.Equal(t, userv1.UserStatus(1), user.Status)
	assert.Equal(t, "https://cdn.example.com/bob.webp", user.ProfileImageUrl)
}
