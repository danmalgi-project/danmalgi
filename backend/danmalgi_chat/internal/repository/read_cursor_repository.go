package repository

import (
	"time"

	"github.com/danmalgi-project/danmalgi-chat-server/internal/domain"
	"github.com/gocql/gocql"
	"github.com/pkg/errors"
)

// ReadCursorRepository 는 유저·채널별 읽은 위치(마지막으로 읽은 메시지 ID)를 다룬다.
// channel_read_cursors 는 user_id 파티션이라 한 유저의 전 채널 읽은 위치를 한 번에 읽을 수 있다.
type ReadCursorRepository interface {
	Find(session *gocql.Session, userID, channelID int64) (int64, bool, error)
	FindAllByUserID(session *gocql.Session, userID int64) (map[int64]int64, error)
	Upsert(session *gocql.Session, userID, channelID, messageID int64) error
}

type ReadCursorRepositoryImpl struct {
}

func NewReadCursorRepository() *ReadCursorRepositoryImpl {
	return &ReadCursorRepositoryImpl{}
}

// Find 는 읽은 위치를 조회한다. 기록이 없으면 (0, false, nil) 을 반환한다.
func (r *ReadCursorRepositoryImpl) Find(session *gocql.Session, userID, channelID int64) (int64, bool, error) {
	var lastReadMessageID int64
	err := session.Query("SELECT last_read_message_id FROM channel_read_cursors WHERE user_id = ? AND channel_id = ?", userID, channelID).
		Scan(&lastReadMessageID)
	if err != nil {
		if err == gocql.ErrNotFound {
			return 0, false, nil
		}
		return 0, false, domain.NewError(errors.WithStack(err), domain.PERSISTENCE_ERROR, "failed to find read cursor")
	}

	return lastReadMessageID, true, nil
}

// FindAllByUserID 는 유저의 모든 채널 읽은 위치를 channel_id → last_read_message_id 로 반환한다.
func (r *ReadCursorRepositoryImpl) FindAllByUserID(session *gocql.Session, userID int64) (map[int64]int64, error) {
	iter := session.Query("SELECT channel_id, last_read_message_id FROM channel_read_cursors WHERE user_id = ?", userID).Iter()

	var channelID, lastReadMessageID int64
	cursors := make(map[int64]int64)
	for iter.Scan(&channelID, &lastReadMessageID) {
		cursors[channelID] = lastReadMessageID
	}

	if err := iter.Close(); err != nil {
		return nil, domain.NewError(errors.WithStack(err), domain.PERSISTENCE_ERROR, "failed to find read cursors")
	}

	return cursors, nil
}

// Upsert 는 읽은 위치를 덮어쓴다. 앞으로만 이동하는지는 호출측(usecase)이 판단한다.
func (r *ReadCursorRepositoryImpl) Upsert(session *gocql.Session, userID, channelID, messageID int64) error {
	if err := session.Query("INSERT INTO channel_read_cursors (user_id, channel_id, last_read_message_id, updated_at) VALUES (?, ?, ?, ?)", userID, channelID, messageID, time.Now()).Exec(); err != nil {
		return domain.NewError(errors.WithStack(err), domain.PERSISTENCE_ERROR, "failed to upsert read cursor")
	}
	return nil
}
