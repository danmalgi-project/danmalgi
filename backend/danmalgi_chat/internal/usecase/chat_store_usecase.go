package usecase

import (
	"context"
	"log/slog"
	"strconv"
	"sync"

	"github.com/danmalgi-project/danmalgi-chat-server/internal/domain"
	"github.com/danmalgi-project/danmalgi-chat-server/internal/repository"
	"github.com/danmalgi-project/danmalgi-chat-server/pkg/generator"
	"github.com/gocql/gocql"
	"golang.org/x/sync/errgroup"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	// maxChannelIDs 는 한 요청에서 처리 가능한 channel_id 개수 상한(방어값).
	maxChannelIDs = 500
	// maxConcurrency 는 채널별 최신 메시지 조회의 동시 실행 한도.
	maxConcurrency = 16

	// lastMessageContentFile 은 본문 없이 첨부만 있는 메시지의 content 대체 토큰이다.
	// 이미지/동영상/일반 파일을 구분하지 않는다(저장된 key 만으로는 원래 타입을 신뢰할 수 없다).
	// 사용자에게 보일 실제 문구는 호출측(backend)이 결정한다.
	lastMessageContentFile = "file"

	// unreadCountCap 은 안 읽은 메시지 수의 상한이다. 100 이면 99 를 넘었다는 뜻이고 클라이언트가 "99+" 로 표시한다.
	unreadCountCap = 100
)

// lastMessageContent 는 채널 목록 미리보기에 쓸 content 를 결정한다.
//   - 본문이 있으면 그대로 사용한다(첨부에 캡션이 달린 경우 포함).
//   - 본문 없이 첨부만 있으면 "file" 토큰을 돌려준다.
func lastMessageContent(dm *domain.DirectMessage) string {
	if dm.Content != "" {
		return dm.Content
	}
	if dm.Filepath != "" {
		return lastMessageContentFile
	}
	return ""
}

type ChatStoreUsecase interface {
	GetLastMessages(ctx context.Context, channelIDs []int64) ([]*domain.ChannelLastMessage, error)
	GetUnreadCounts(ctx context.Context, userID int64, queries []domain.UnreadCountQuery) ([]*domain.ChannelUnreadCount, error)
}

type ChatStoreUsecaseImpl struct {
	session                 *gocql.Session
	directMessageRepository repository.DirectMessageRepository
	readCursorRepository    repository.ReadCursorRepository
	logger                  *slog.Logger
}

func NewChatStoreUsecase(
	session *gocql.Session,
	directMessageRepository repository.DirectMessageRepository,
	readCursorRepository repository.ReadCursorRepository,
	logger *slog.Logger,
) *ChatStoreUsecaseImpl {
	return &ChatStoreUsecaseImpl{
		session:                 session,
		directMessageRepository: directMessageRepository,
		readCursorRepository:    readCursorRepository,
		logger:                  logger,
	}
}

// GetLastMessages 는 요청된 channel_id 각각에 대해 파티션 최신 메시지 1건을 bounded 병렬로 조회한다.
//   - 개별 채널 실패(조회 에러 / 빈 채널 / user_id 파싱 실패)는 해당 채널만 생략(graceful skip)하고
//     RPC 전체는 성공한다. ctx 취소만 전파한다.
func (c *ChatStoreUsecaseImpl) GetLastMessages(ctx context.Context, channelIDs []int64) ([]*domain.ChannelLastMessage, error) {
	if len(channelIDs) == 0 {
		return []*domain.ChannelLastMessage{}, nil
	}
	if len(channelIDs) > maxChannelIDs {
		return nil, status.Errorf(codes.InvalidArgument, "too many channel_ids: %d (max %d)", len(channelIDs), maxChannelIDs)
	}

	g, ctx := errgroup.WithContext(ctx)
	g.SetLimit(maxConcurrency)

	var (
		mu      sync.Mutex
		results = make([]*domain.ChannelLastMessage, 0, len(channelIDs))
	)

	for _, channelID := range channelIDs {
		channelID := channelID
		g.Go(func() error {
			// ctx 취소 시 조기 종료(불필요한 조회 방지).
			if err := ctx.Err(); err != nil {
				return err
			}

			dm, err := c.directMessageRepository.FindLastByChannelID(c.session, channelID)
			if err != nil {
				// 개별 채널 조회 실패 → 로그만 남기고 skip(group 실패시키지 않음).
				c.logger.Warn("failed to find last message; skipping channel",
					"channel_id", channelID, "error", err)
				return nil
			}
			if dm == nil {
				// 빈 채널 → 응답에서 생략.
				return nil
			}

			senderID, err := strconv.ParseInt(dm.UserID, 10, 64)
			if err != nil {
				// user_id 파싱 실패 → 로그만 남기고 skip.
				c.logger.Warn("failed to parse user_id; skipping channel",
					"channel_id", channelID, "user_id", dm.UserID, "error", err)
				return nil
			}

			last := &domain.ChannelLastMessage{
				ChannelID: dm.ChannelID,
				MessageID: dm.ID,
				Content:   lastMessageContent(dm),
				SenderID:  senderID,
				CreatedAt: dm.CreatedAt,
			}

			mu.Lock()
			results = append(results, last)
			mu.Unlock()
			return nil
		})
	}

	if err := g.Wait(); err != nil {
		// goroutine 에서 nil 만 반환하므로 여기 도달하는 err 는 ctx 취소뿐이다.
		return nil, err
	}

	return results, nil
}

// GetUnreadCounts 는 요청된 채널 각각에 대해 userID 의 안 읽은 메시지 수를 bounded 병렬로 센다.
//   - 하한은 max(읽은 위치, joined_at 시각의 최소 ID - 1) 이다. 둘 다 없으면 채널 처음부터 센다.
//   - 본인이 보낸 메시지는 세지 않고, unreadCountCap 까지만 센다.
//   - 읽은 위치 조회 실패는 RPC 전체 실패다. 개별 채널 실패는 해당 채널만 생략하고 ctx 취소만 전파한다.
func (c *ChatStoreUsecaseImpl) GetUnreadCounts(ctx context.Context, userID int64, queries []domain.UnreadCountQuery) ([]*domain.ChannelUnreadCount, error) {
	if userID <= 0 {
		return nil, status.Errorf(codes.InvalidArgument, "invalid user_id: %d", userID)
	}
	if len(queries) == 0 {
		return []*domain.ChannelUnreadCount{}, nil
	}
	if len(queries) > maxChannelIDs {
		return nil, status.Errorf(codes.InvalidArgument, "too many channels: %d (max %d)", len(queries), maxChannelIDs)
	}

	cursors, err := c.readCursorRepository.FindAllByUserID(c.session, userID)
	if err != nil {
		return nil, err
	}

	// channel_messages.user_id 는 text 다.
	excludeUserID := strconv.FormatInt(userID, 10)

	g, ctx := errgroup.WithContext(ctx)
	g.SetLimit(maxConcurrency)

	var (
		mu      sync.Mutex
		results = make([]*domain.ChannelUnreadCount, 0, len(queries))
	)

	for _, query := range queries {
		query := query
		g.Go(func() error {
			if err := ctx.Err(); err != nil {
				return err
			}

			afterID := cursors[query.ChannelID]
			if query.JoinedAt != nil {
				// joined_at 이후 메시지는 id >= MinIDAt(joined_at) 이므로 id > MinIDAt-1 로 센다.
				if joinedAfterID := generator.MinIDAt(*query.JoinedAt) - 1; joinedAfterID > afterID {
					afterID = joinedAfterID
				}
			}

			count, err := c.directMessageRepository.CountAfter(c.session, query.ChannelID, afterID, excludeUserID, unreadCountCap)
			if err != nil {
				c.logger.Warn("failed to count unread messages; skipping channel",
					"channel_id", query.ChannelID, "user_id", userID, "error", err)
				return nil
			}

			mu.Lock()
			results = append(results, &domain.ChannelUnreadCount{
				ChannelID: query.ChannelID,
				Count:     int32(count),
			})
			mu.Unlock()
			return nil
		})
	}

	if err := g.Wait(); err != nil {
		return nil, err
	}

	return results, nil
}
