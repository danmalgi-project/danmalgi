package repository

import (
	"time"

	"github.com/danmalgi-project/danmalgi-chat-server/internal/domain"
	"github.com/danmalgi-project/danmalgi-chat-server/pkg/generator"
	"github.com/gocql/gocql"
	"github.com/pkg/errors"
)

type DirectMessageRepository interface {
	Create(session *gocql.Session, channelId int64, userId string, content, filepath string) (*domain.DirectMessage, error)
	FindAllByChannelIdWithPagination(session *gocql.Session, channelId int64, messageId *int64, limit int32) ([]*domain.DirectMessage, error)
	FindByChannelIDAndMessageID(session *gocql.Session, channelID, messageID int64) (*domain.DirectMessage, error)
	FindLastByChannelID(session *gocql.Session, channelID int64) (*domain.DirectMessage, error)
	CountAfter(session *gocql.Session, channelID, afterID int64, excludeUserID string, limit int) (int, error)
	Update(session *gocql.Session, channelId, messageId int64, content string) error
	Delete(session *gocql.Session, channelId, messageId int64) error
}

type DirectMessageRepositoryImpl struct {
}

func NewDirectMessageRepository() *DirectMessageRepositoryImpl {
	return &DirectMessageRepositoryImpl{}
}

func (d *DirectMessageRepositoryImpl) Create(
	session *gocql.Session,
	channelId int64,
	userId string,
	content, filepath string,
) (*domain.DirectMessage, error) {
	id := generator.Node.Generate().Int64()
	createdAt := time.Now()

	query := `INSERT INTO channel_messages (channel_id, user_id, id, status, created_at, updated_at, content, file) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`
	if err := session.Query(query, channelId, userId, id, 0, createdAt, nil, content, filepath).Exec(); err != nil {
		return nil, domain.NewError(errors.WithStack(err), domain.PERSISTENCE_ERROR, "failed to create message")
	}

	return &domain.DirectMessage{
		ChannelID: channelId,
		UserID:    userId,
		ID:        id,
		Content:   content,
		Filepath:  filepath,
		Status:    0,
		CreatedAt: createdAt,
	}, nil
}

func (d *DirectMessageRepositoryImpl) FindAllByChannelIdWithPagination(
	session *gocql.Session,
	channelId int64,
	messageId *int64,
	limit int32,
) ([]*domain.DirectMessage, error) {
	var iter *gocql.Iter
	if messageId == nil {
		iter = session.Query("SELECT user_id, id, status, content, file, created_at, updated_at FROM channel_messages WHERE channel_id = ? LIMIT ?", channelId, limit).Iter()
	} else {
		iter = session.Query("SELECT user_id, id, status, content, file, created_at, updated_at FROM channel_messages WHERE channel_id = ? AND id < ? LIMIT ?", channelId, messageId, limit).Iter()
	}

	var userId string
	var id int64
	var status int
	var content, filepath string
	var createdAt, updatedAt time.Time

	var directMessages []*domain.DirectMessage
	for iter.Scan(&userId, &id, &status, &content, &filepath, &createdAt, &updatedAt) {
		directMessages = append(directMessages, &domain.DirectMessage{
			ChannelID: channelId,
			UserID:    userId,
			ID:        id,
			Status:    status,
			Content:   content,
			Filepath:  filepath,
			CreatedAt: createdAt,
			UpdatedAt: updatedAt,
		})
	}

	if err := iter.Close(); err != nil {
		return nil, domain.NewError(errors.WithStack(err), domain.INTERNAL, "database error")
	}

	return directMessages, nil
}

func (d *DirectMessageRepositoryImpl) FindByChannelIDAndMessageID(session *gocql.Session, channelID, messageID int64) (*domain.DirectMessage, error) {
	var userId string
	var status int
	var content, filepath string
	var createdAt, updatedAt time.Time

	err := session.Query("SELECT user_id, status, content, file, created_at, updated_at FROM channel_messages WHERE channel_id = ? AND id = ?", channelID, messageID).
		Scan(&userId, &status, &content, &filepath, &createdAt, &updatedAt)
	if err != nil {
		switch err {
		case gocql.ErrNotFound:
			return nil, domain.NewError(errors.WithStack(err), domain.PERSISTENCE_ERROR, "failed to find message because it does not exist")
		default:
			return nil, domain.NewError(errors.WithStack(err), domain.PERSISTENCE_ERROR, "failed to find message")
		}
	}

	return &domain.DirectMessage{
		ChannelID: channelID,
		UserID:    userId,
		ID:        messageID,
		Status:    status,
		Content:   content,
		Filepath:  filepath,
		CreatedAt: createdAt,
		UpdatedAt: updatedAt,
	}, nil
}

// FindLastByChannelID 는 채널 파티션의 최신 메시지 1건을 조회한다.
// channel_messages 는 CLUSTERING ORDER BY (id DESC) 이므로 파티션의 첫 행이 곧 최신 메시지다.
// → ORDER BY 없이 LIMIT 1 만으로 마지막 메시지를 얻는다.
// 빈 채널(파티션에 행 없음)은 정상 결과로 (nil, nil) 을 반환한다.
func (d *DirectMessageRepositoryImpl) FindLastByChannelID(session *gocql.Session, channelID int64) (*domain.DirectMessage, error) {
	var userId string
	var id int64
	var content string
	var file string
	var createdAt time.Time

	err := session.Query("SELECT id, user_id, content, file, created_at FROM channel_messages WHERE channel_id = ? LIMIT 1", channelID).
		Scan(&id, &userId, &content, &file, &createdAt)
	if err != nil {
		if err == gocql.ErrNotFound {
			// 빈 채널: 에러가 아니라 "마지막 메시지 없음"을 의미한다.
			return nil, nil
		}
		return nil, domain.NewError(errors.WithStack(err), domain.PERSISTENCE_ERROR, "failed to find last message")
	}

	return &domain.DirectMessage{
		ChannelID: channelID,
		UserID:    userId,
		ID:        id,
		Content:   content,
		Filepath:  file,
		CreatedAt: createdAt,
	}, nil
}

// CountAfter 는 채널에서 id > afterID 이고 excludeUserID 가 보내지 않은 메시지 수를 limit 까지만 센다.
// limit 에 도달하면 나머지는 훑지 않는다. 훑는 행 수는 최대 limit + (그 구간의 excludeUserID 메시지 수) 이다.
// CQL LIMIT 으로 자르지 않는다 — excludeUserID 의 메시지도 LIMIT 을 차지해 실제보다 적게 센다.
func (d *DirectMessageRepositoryImpl) CountAfter(
	session *gocql.Session,
	channelID, afterID int64,
	excludeUserID string,
	limit int,
) (int, error) {
	iter := session.Query("SELECT user_id FROM channel_messages WHERE channel_id = ? AND id > ?", channelID, afterID).
		PageSize(limit).
		Iter()

	var userId string
	count := 0
	for count < limit && iter.Scan(&userId) {
		if userId == excludeUserID {
			continue
		}
		count++
	}

	if err := iter.Close(); err != nil {
		return 0, domain.NewError(errors.WithStack(err), domain.PERSISTENCE_ERROR, "failed to count messages")
	}

	return count, nil
}

func (d *DirectMessageRepositoryImpl) Update(
	session *gocql.Session,
	channelId, messageId int64,
	content string,
) error {
	if err := session.Query("UPDATE channel_messages SET content = ?, updated_at = ? WHERE channel_id = ? AND id = ?", content, time.Now(), channelId, messageId).Exec(); err != nil {
		return domain.NewError(errors.WithStack(err), domain.PERSISTENCE_ERROR, "failed to update message")
	}
	return nil
}

func (d *DirectMessageRepositoryImpl) Delete(session *gocql.Session, channelId, messageId int64) error {
	if err := session.Query("DELETE FROM channel_messages WHERE channel_id = ? AND id = ?", channelId, messageId).Exec(); err != nil {
		return domain.NewError(errors.WithStack(err), domain.PERSISTENCE_ERROR, "failed to delete message")
	}
	return nil
}
