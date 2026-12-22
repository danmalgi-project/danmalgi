package test

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/danmalgi-project/danmalgi-chat-server/internal/domain"
	repositorymocks "github.com/danmalgi-project/danmalgi-chat-server/internal/repository/mocks"
	"github.com/danmalgi-project/danmalgi-chat-server/internal/usecase"
	"github.com/danmalgi-project/danmalgi-chat-server/pkg/generator"
	"github.com/pkg/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func newChatStoreUsecase(dmRepo *repositorymocks.DirectMessageRepository) usecase.ChatStoreUsecase {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return usecase.NewChatStoreUsecase(nil, dmRepo, nil, logger)
}

func storeDM(channelID int64, userID, content string) *domain.DirectMessage {
	return storeDMWithFile(channelID, userID, content, "")
}

func storeDMWithFile(channelID int64, userID, content, filepath string) *domain.DirectMessage {
	return &domain.DirectMessage{
		ChannelID: channelID,
		UserID:    userID,
		ID:        channelID * 10,
		Content:   content,
		Filepath:  filepath,
		CreatedAt: time.Now(),
	}
}

// Case 1: 여러 채널 각각 DM 반환 → 전부 매핑, SenderID 파싱, 요청 개수만큼 repo 호출.
func TestGetLastMessages_Success(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}

	dmMock.On("FindLastByChannelID", mock.Anything, int64(1)).Return(storeDM(1, "11", "hi-1"), nil)
	dmMock.On("FindLastByChannelID", mock.Anything, int64(2)).Return(storeDM(2, "22", "hi-2"), nil)
	dmMock.On("FindLastByChannelID", mock.Anything, int64(3)).Return(storeDM(3, "33", "hi-3"), nil)

	uc := newChatStoreUsecase(dmMock)

	result, err := uc.GetLastMessages(context.Background(), []int64{1, 2, 3})
	require.NoError(t, err)
	require.Len(t, result, 3)

	byChannel := map[int64]*domain.ChannelLastMessage{}
	for _, m := range result {
		byChannel[m.ChannelID] = m
	}

	assert.Equal(t, int64(11), byChannel[1].SenderID)
	assert.Equal(t, "hi-1", byChannel[1].Content)
	assert.Equal(t, int64(10), byChannel[1].MessageID)
	assert.Equal(t, int64(22), byChannel[2].SenderID)
	assert.Equal(t, int64(33), byChannel[3].SenderID)

	dmMock.AssertNumberOfCalls(t, "FindLastByChannelID", 3)
}

// Case 2: 빈 채널(nil, nil) → 결과에서 제외, RPC 성공.
func TestGetLastMessages_EmptyChannelSkipped(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}

	dmMock.On("FindLastByChannelID", mock.Anything, int64(1)).Return(storeDM(1, "11", "hi-1"), nil)
	dmMock.On("FindLastByChannelID", mock.Anything, int64(2)).Return(nil, nil)

	uc := newChatStoreUsecase(dmMock)

	result, err := uc.GetLastMessages(context.Background(), []int64{1, 2})
	require.NoError(t, err)
	require.Len(t, result, 1)
	assert.Equal(t, int64(1), result[0].ChannelID)
}

// Case 3: 한 채널 repo 에러 → 그 채널만 제외, 나머지 정상, 전체 에러 없음(graceful).
func TestGetLastMessages_RepoErrorSkipped(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}

	dmMock.On("FindLastByChannelID", mock.Anything, int64(1)).Return(storeDM(1, "11", "hi-1"), nil)
	dmMock.On("FindLastByChannelID", mock.Anything, int64(2)).Return(nil, errors.New("db error"))

	uc := newChatStoreUsecase(dmMock)

	result, err := uc.GetLastMessages(context.Background(), []int64{1, 2})
	require.NoError(t, err)
	require.Len(t, result, 1)
	assert.Equal(t, int64(1), result[0].ChannelID)
}

// Case 4: user_id 가 비숫자 문자열 → 해당 채널 제외.
func TestGetLastMessages_ParseFailureSkipped(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}

	dmMock.On("FindLastByChannelID", mock.Anything, int64(1)).Return(storeDM(1, "11", "hi-1"), nil)
	dmMock.On("FindLastByChannelID", mock.Anything, int64(2)).Return(storeDM(2, "not-a-number", "hi-2"), nil)

	uc := newChatStoreUsecase(dmMock)

	result, err := uc.GetLastMessages(context.Background(), []int64{1, 2})
	require.NoError(t, err)
	require.Len(t, result, 1)
	assert.Equal(t, int64(1), result[0].ChannelID)
}

// Case 5: 빈 입력 → 빈 결과, repo 미호출.
func TestGetLastMessages_EmptyInput(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}
	uc := newChatStoreUsecase(dmMock)

	result, err := uc.GetLastMessages(context.Background(), []int64{})
	require.NoError(t, err)
	assert.Empty(t, result)
	dmMock.AssertNotCalled(t, "FindLastByChannelID", mock.Anything, mock.Anything)
}

// Case 6: 입력 상한 초과 → InvalidArgument.
func TestGetLastMessages_TooManyChannels(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}
	uc := newChatStoreUsecase(dmMock)

	channelIDs := make([]int64, 501)
	for i := range channelIDs {
		channelIDs[i] = int64(i + 1)
	}

	_, err := uc.GetLastMessages(context.Background(), channelIDs)
	require.Error(t, err)
	st, ok := status.FromError(err)
	require.True(t, ok)
	assert.Equal(t, codes.InvalidArgument, st.Code())
}

// Case 7: 본문 없이 첨부만 있는 메시지 → 첨부 종류와 무관하게 content 가 "file" 토큰으로 대체된다.
func TestGetLastMessages_FileOnlyMessage(t *testing.T) {
	keys := map[string]string{
		"이미지":  "3f2b1c8e-0d4a-4f6b-9c1e-7a2d5b8e0f13.webp",
		"동영상":  "3f2b1c8e-0d4a-4f6b-9c1e-7a2d5b8e0f13.mp4",
		"일반 파일": "3f2b1c8e-0d4a-4f6b-9c1e-7a2d5b8e0f13.bin",
	}

	for name, key := range keys {
		t.Run(name, func(t *testing.T) {
			dmMock := &repositorymocks.DirectMessageRepository{}
			dmMock.On("FindLastByChannelID", mock.Anything, int64(1)).
				Return(storeDMWithFile(1, "11", "", key), nil)

			uc := newChatStoreUsecase(dmMock)

			result, err := uc.GetLastMessages(context.Background(), []int64{1})
			require.NoError(t, err)
			require.Len(t, result, 1)
			assert.Equal(t, "file", result[0].Content)
		})
	}
}

// Case 8: 첨부에 캡션이 달린 경우 → 본문이 우선이라 토큰으로 대체하지 않는다.
func TestGetLastMessages_FileWithCaptionKeepsContent(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}

	dmMock.On("FindLastByChannelID", mock.Anything, int64(1)).
		Return(storeDMWithFile(1, "11", "사진 첨부", "3f2b1c8e-0d4a-4f6b-9c1e-7a2d5b8e0f13.webp"), nil)

	uc := newChatStoreUsecase(dmMock)

	result, err := uc.GetLastMessages(context.Background(), []int64{1})
	require.NoError(t, err)
	require.Len(t, result, 1)
	assert.Equal(t, "사진 첨부", result[0].Content)
}

// Case 9: 본문·첨부 모두 없는 메시지 → 빈 content 유지(토큰으로 오인하지 않는다).
func TestGetLastMessages_NoContentNoFile(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}

	dmMock.On("FindLastByChannelID", mock.Anything, int64(1)).
		Return(storeDMWithFile(1, "11", "", ""), nil)

	uc := newChatStoreUsecase(dmMock)

	result, err := uc.GetLastMessages(context.Background(), []int64{1})
	require.NoError(t, err)
	require.Len(t, result, 1)
	assert.Empty(t, result[0].Content)
}

// --- GetUnreadCounts ---

func newUnreadCountsUsecase(dmRepo *repositorymocks.DirectMessageRepository, cursorRepo *repositorymocks.MockReadCursorRepository) usecase.ChatStoreUsecase {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return usecase.NewChatStoreUsecase(nil, dmRepo, cursorRepo, logger)
}

func unreadByChannel(result []*domain.ChannelUnreadCount) map[int64]*domain.ChannelUnreadCount {
	byChannel := map[int64]*domain.ChannelUnreadCount{}
	for _, c := range result {
		byChannel[c.ChannelID] = c
	}
	return byChannel
}

// 읽은 위치 이후부터, 본인 user_id 를 문자열로 넘겨 센다. 읽은 위치가 없으면 0 부터.
func TestGetUnreadCounts_UsesReadCursor(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}
	cursorMock := repositorymocks.NewMockReadCursorRepository(t)

	cursorMock.EXPECT().FindAllByUserID(mock.Anything, int64(7)).Return(map[int64]int64{1: 100}, nil)
	dmMock.On("CountAfter", mock.Anything, int64(1), int64(100), "7", 100).Return(3, nil)
	dmMock.On("CountAfter", mock.Anything, int64(2), int64(0), "7", 100).Return(100, nil)

	uc := newUnreadCountsUsecase(dmMock, cursorMock)
	result, err := uc.GetUnreadCounts(context.Background(), 7, []domain.UnreadCountQuery{{ChannelID: 1}, {ChannelID: 2}})
	require.NoError(t, err)

	byChannel := unreadByChannel(result)
	require.Len(t, byChannel, 2)
	assert.Equal(t, &domain.ChannelUnreadCount{ChannelID: 1, Count: 3}, byChannel[1])
	assert.Equal(t, &domain.ChannelUnreadCount{ChannelID: 2, Count: 100}, byChannel[2])
	dmMock.AssertExpectations(t)
}

// joined_at 하한이 읽은 위치보다 뒤면 joined_at 기준, 앞이면 읽은 위치 기준.
func TestGetUnreadCounts_JoinedAtLowerBound(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}
	cursorMock := repositorymocks.NewMockReadCursorRepository(t)

	joinedAt := time.Now().Add(-time.Hour)
	joinedAfterID := generator.MinIDAt(joinedAt) - 1
	laterCursor := generator.MinIDAt(time.Now())

	cursorMock.EXPECT().FindAllByUserID(mock.Anything, int64(7)).Return(map[int64]int64{1: 100, 2: laterCursor}, nil)
	dmMock.On("CountAfter", mock.Anything, int64(1), joinedAfterID, "7", 100).Return(1, nil)
	dmMock.On("CountAfter", mock.Anything, int64(2), laterCursor, "7", 100).Return(2, nil)
	dmMock.On("CountAfter", mock.Anything, int64(3), joinedAfterID, "7", 100).Return(5, nil)

	uc := newUnreadCountsUsecase(dmMock, cursorMock)
	result, err := uc.GetUnreadCounts(context.Background(), 7, []domain.UnreadCountQuery{
		{ChannelID: 1, JoinedAt: &joinedAt},
		{ChannelID: 2, JoinedAt: &joinedAt},
		{ChannelID: 3, JoinedAt: &joinedAt},
	})
	require.NoError(t, err)
	require.Len(t, result, 3)
	dmMock.AssertExpectations(t)
}

func TestGetUnreadCounts_ChannelFailureSkipped(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}
	cursorMock := repositorymocks.NewMockReadCursorRepository(t)

	cursorMock.EXPECT().FindAllByUserID(mock.Anything, int64(7)).Return(map[int64]int64{}, nil)
	dmMock.On("CountAfter", mock.Anything, int64(1), int64(0), "7", 100).Return(1, nil)
	dmMock.On("CountAfter", mock.Anything, int64(2), int64(0), "7", 100).Return(0, errors.New("boom"))

	uc := newUnreadCountsUsecase(dmMock, cursorMock)
	result, err := uc.GetUnreadCounts(context.Background(), 7, []domain.UnreadCountQuery{{ChannelID: 1}, {ChannelID: 2}})
	require.NoError(t, err)
	require.Len(t, result, 1)
	assert.Equal(t, int64(1), result[0].ChannelID)
}

func TestGetUnreadCounts_CursorFailureFailsRPC(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}
	cursorMock := repositorymocks.NewMockReadCursorRepository(t)

	cursorMock.EXPECT().FindAllByUserID(mock.Anything, int64(7)).Return(nil, errors.New("boom"))

	uc := newUnreadCountsUsecase(dmMock, cursorMock)
	_, err := uc.GetUnreadCounts(context.Background(), 7, []domain.UnreadCountQuery{{ChannelID: 1}})
	require.Error(t, err)
	dmMock.AssertNotCalled(t, "CountAfter")
}

func TestGetUnreadCounts_InvalidInput(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}
	cursorMock := repositorymocks.NewMockReadCursorRepository(t)
	uc := newUnreadCountsUsecase(dmMock, cursorMock)

	_, err := uc.GetUnreadCounts(context.Background(), 0, []domain.UnreadCountQuery{{ChannelID: 1}})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	tooMany := make([]domain.UnreadCountQuery, 501)
	_, err = uc.GetUnreadCounts(context.Background(), 7, tooMany)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestGetUnreadCounts_EmptyChannels(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}
	cursorMock := repositorymocks.NewMockReadCursorRepository(t)
	uc := newUnreadCountsUsecase(dmMock, cursorMock)

	result, err := uc.GetUnreadCounts(context.Background(), 7, nil)
	require.NoError(t, err)
	assert.Empty(t, result)
}

func TestGetUnreadCounts_ContextCanceled(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}
	cursorMock := repositorymocks.NewMockReadCursorRepository(t)

	cursorMock.EXPECT().FindAllByUserID(mock.Anything, int64(7)).Return(map[int64]int64{}, nil)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	uc := newUnreadCountsUsecase(dmMock, cursorMock)
	_, err := uc.GetUnreadCounts(ctx, 7, []domain.UnreadCountQuery{{ChannelID: 1}})
	require.ErrorIs(t, err, context.Canceled)
	dmMock.AssertNotCalled(t, "CountAfter")
}
