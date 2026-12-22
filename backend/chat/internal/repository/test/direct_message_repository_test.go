//go:build integration

package test

import (
	"testing"
	"time"

	. "github.com/danmalgi-project/danmalgi-chat-server/internal/repository"
	"github.com/danmalgi-project/danmalgi-chat-server/pkg/generator"
	"github.com/gocql/gocql"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestSession(t *testing.T) *gocql.Session {
	t.Helper()
	cluster := gocql.NewCluster("127.0.0.1")
	cluster.Keyspace = "danmalgi"
	cluster.Consistency = gocql.Quorum
	cluster.Timeout = 5 * time.Second
	session, err := cluster.CreateSession()
	require.NoError(t, err, "Cassandra 연결 실패")
	t.Cleanup(func() { session.Close() })
	return session
}

func TestDirectMessageRepository_Create(t *testing.T) {
	session := newTestSession(t)
	repo := NewDirectMessageRepository()

	channelID := int64(1)
	userID := "42"
	content := "hello"
	filepath := ""

	dm, err := repo.Create(session, channelID, userID, content, filepath)
	require.NoError(t, err)

	assert.Equal(t, channelID, dm.ChannelID)
	assert.Equal(t, userID, dm.UserID)
	assert.NotZero(t, dm.ID)
	assert.Equal(t, content, dm.Content)
	assert.Equal(t, 0, dm.Status)
	assert.False(t, dm.CreatedAt.IsZero())

	// 정리
	_ = session.Query("DELETE FROM channel_messages WHERE channel_id = ? AND id = ?", channelID, dm.ID).Exec()
}

func TestDirectMessageRepository_FindAllByChannelIdWithPagination(t *testing.T) {
	session := newTestSession(t)
	repo := NewDirectMessageRepository()

	channelID := int64(2)
	userID := "99"

	dm, err := repo.Create(session, channelID, userID, "test message", "")
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = session.Query("DELETE FROM channel_messages WHERE channel_id = ? AND id = ?", channelID, dm.ID).Exec()
	})

	// 페이지네이션 없이 조회
	messages, err := repo.FindAllByChannelIdWithPagination(session, channelID, nil, 10)
	require.NoError(t, err)
	require.NotEmpty(t, messages)

	found := messages[0]
	assert.Equal(t, channelID, found.ChannelID)
	assert.Equal(t, userID, found.UserID)
	assert.NotZero(t, found.ID)
	assert.GreaterOrEqual(t, found.Status, 0)

	// 페이지네이션 있는 조회 — dm.ID 기준으로 이전 메시지
	nextID := dm.ID + 1
	messages2, err := repo.FindAllByChannelIdWithPagination(session, channelID, &nextID, 10)
	require.NoError(t, err)
	assert.NotEmpty(t, messages2)
}

func TestDirectMessageRepository_FindByChannelIDAndMessageID(t *testing.T) {
	session := newTestSession(t)
	repo := NewDirectMessageRepository()

	channelID := int64(3)
	userID := "77"

	dm, err := repo.Create(session, channelID, userID, "find me", "")
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = session.Query("DELETE FROM channel_messages WHERE channel_id = ? AND id = ?", channelID, dm.ID).Exec()
	})

	found, err := repo.FindByChannelIDAndMessageID(session, channelID, dm.ID)
	require.NoError(t, err)

	assert.Equal(t, channelID, found.ChannelID)
	assert.Equal(t, userID, found.UserID)
	assert.Equal(t, dm.ID, found.ID)
	assert.Equal(t, "find me", found.Content)
	assert.GreaterOrEqual(t, found.Status, 0)
}

func TestDirectMessageRepository_Update(t *testing.T) {
	session := newTestSession(t)
	repo := NewDirectMessageRepository()

	channelID := int64(4)
	userID := "55"

	dm, err := repo.Create(session, channelID, userID, "original", "")
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = session.Query("DELETE FROM channel_messages WHERE channel_id = ? AND id = ?", channelID, dm.ID).Exec()
	})

	// userId 없이 channelId + messageId 만으로 업데이트
	err = repo.Update(session, channelID, dm.ID, "updated")
	require.NoError(t, err)

	found, err := repo.FindByChannelIDAndMessageID(session, channelID, dm.ID)
	require.NoError(t, err)
	assert.Equal(t, "updated", found.Content)
}

func TestDirectMessageRepository_FindLastByChannelID(t *testing.T) {
	session := newTestSession(t)
	repo := NewDirectMessageRepository()

	channelID := int64(6)
	userID := "88"

	// 같은 채널에 2건 생성 → id DESC 클러스터링이라 가장 큰 id(최신) 가 반환되어야 한다.
	first, err := repo.Create(session, channelID, userID, "first", "")
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = session.Query("DELETE FROM channel_messages WHERE channel_id = ? AND id = ?", channelID, first.ID).Exec()
	})

	second, err := repo.Create(session, channelID, userID, "second", "")
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = session.Query("DELETE FROM channel_messages WHERE channel_id = ? AND id = ?", channelID, second.ID).Exec()
	})

	// second 의 id 가 더 큼(snowflake 단조증가) → 최신 메시지
	require.Greater(t, second.ID, first.ID)

	found, err := repo.FindLastByChannelID(session, channelID)
	require.NoError(t, err)
	require.NotNil(t, found)

	assert.Equal(t, channelID, found.ChannelID)
	assert.Equal(t, second.ID, found.ID)
	assert.Equal(t, userID, found.UserID)
	assert.Equal(t, "second", found.Content)
	assert.False(t, found.CreatedAt.IsZero())
}

func TestDirectMessageRepository_FindLastByChannelID_WithFile(t *testing.T) {
	session := newTestSession(t)
	repo := NewDirectMessageRepository()

	channelID := int64(7)
	userID := "88"
	fileKey := "3f2b1c8e-0d4a-4f6b-9c1e-7a2d5b8e0f13.webp"

	// 본문 없이 첨부만 있는 메시지 → file 컬럼이 Filepath 로 채워져야 한다.
	dm, err := repo.Create(session, channelID, userID, "", fileKey)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = session.Query("DELETE FROM channel_messages WHERE channel_id = ? AND id = ?", channelID, dm.ID).Exec()
	})

	found, err := repo.FindLastByChannelID(session, channelID)
	require.NoError(t, err)
	require.NotNil(t, found)

	assert.Equal(t, dm.ID, found.ID)
	assert.Empty(t, found.Content)
	assert.Equal(t, fileKey, found.Filepath)
}

func TestDirectMessageRepository_FindLastByChannelID_EmptyChannel(t *testing.T) {
	session := newTestSession(t)
	repo := NewDirectMessageRepository()

	// 존재하지 않는 채널 → (nil, nil)
	channelID := int64(999999999)

	found, err := repo.FindLastByChannelID(session, channelID)
	require.NoError(t, err)
	assert.Nil(t, found)
}

func TestDirectMessageRepository_Delete(t *testing.T) {
	session := newTestSession(t)
	repo := NewDirectMessageRepository()

	channelID := int64(5)
	userID := "33"

	dm, err := repo.Create(session, channelID, userID, "to be deleted", "")
	require.NoError(t, err)

	// userId 없이 channelId + messageId 만으로 삭제
	err = repo.Delete(session, channelID, dm.ID)
	require.NoError(t, err)

	_, err = repo.FindByChannelIDAndMessageID(session, channelID, dm.ID)
	assert.Error(t, err, "삭제 후 조회 시 에러가 발생해야 함")
}

func TestDirectMessageRepository_CountAfter(t *testing.T) {
	session := newTestSession(t)
	repo := NewDirectMessageRepository()
	channelID := generator.Node.Generate().Int64()

	first, err := repo.Create(session, channelID, "1", "read", "")
	require.NoError(t, err)
	_, err = repo.Create(session, channelID, "2", "mine", "")
	require.NoError(t, err)
	for i := 0; i < 3; i++ {
		_, err = repo.Create(session, channelID, "1", "unread", "")
		require.NoError(t, err)
	}
	deleted, err := repo.Create(session, channelID, "1", "deleted", "")
	require.NoError(t, err)
	require.NoError(t, repo.Delete(session, channelID, deleted.ID))

	t.Run("읽은 위치 이후, 본인 메시지와 삭제된 메시지 제외", func(t *testing.T) {
		count, err := repo.CountAfter(session, channelID, first.ID, "2", 100)
		require.NoError(t, err)
		assert.Equal(t, 3, count)
	})

	t.Run("처음부터", func(t *testing.T) {
		count, err := repo.CountAfter(session, channelID, 0, "2", 100)
		require.NoError(t, err)
		assert.Equal(t, 4, count)
	})

	t.Run("상한에서 멈춤", func(t *testing.T) {
		count, err := repo.CountAfter(session, channelID, 0, "2", 2)
		require.NoError(t, err)
		assert.Equal(t, 2, count)
	})

	// id 내림차순으로 훑으면 unread 3건 → 본인 메시지 → first 순이다.
	// 행 수로 자르면(CQL LIMIT 4) 본인 메시지가 한 자리를 먹어 3 이 나온다.
	t.Run("본인 메시지가 상한 안에 섞여도 상한까지 센다", func(t *testing.T) {
		count, err := repo.CountAfter(session, channelID, 0, "2", 4)
		require.NoError(t, err)
		assert.Equal(t, 4, count)
	})
}
