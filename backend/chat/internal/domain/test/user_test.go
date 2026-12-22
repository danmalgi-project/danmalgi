package test

import (
	"encoding/json"
	"testing"

	"github.com/danmalgi-project/danmalgi-chat-server/internal/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Redis 유저 캐시(user:<id>) 포맷.
const userCacheJSON = `{"id":1,"email":"a@example.com","name":"UserA","tag":"0001","deviceId":"device-1","status":1,"profileImageUrl":"https://cdn.example.com/a.webp"}`

func TestUser_UnmarshalBinary_CacheFormat(t *testing.T) {
	user := &domain.User{}

	err := user.UnmarshalBinary([]byte(userCacheJSON))

	require.NoError(t, err)
	assert.Equal(t, &domain.User{
		ID:              1,
		Email:           "a@example.com",
		Name:            "UserA",
		Tag:             "0001",
		DeviceId:        "device-1",
		Status:          1,
		ProfileImageUrl: "https://cdn.example.com/a.webp",
	}, user)
}

// 옛 포맷 캐시에 남아 있을 수 있는 oauthType 키가 역직렬화를 깨뜨리지 않아야 한다.
func TestUser_UnmarshalBinary_IgnoresUnknownKeys(t *testing.T) {
	user := &domain.User{}

	err := user.UnmarshalBinary([]byte(`{"id":1,"oauthType":2,"identifyId":"x"}`))

	require.NoError(t, err)
	assert.Equal(t, &domain.User{ID: 1}, user)
}

// Unmarshal은 키 대소문자를 구분하지 않으므로, 태그 누락·오타는 Marshal 키 집합으로만 잡힌다.
func TestUser_MarshalBinary_KeysMatchCacheContract(t *testing.T) {
	user := &domain.User{ID: 1}

	b, err := user.MarshalBinary()
	require.NoError(t, err)

	var m map[string]any
	require.NoError(t, json.Unmarshal(b, &m))

	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	assert.ElementsMatch(t, []string{"id", "email", "name", "tag", "deviceId", "status", "profileImageUrl"}, keys)
}
