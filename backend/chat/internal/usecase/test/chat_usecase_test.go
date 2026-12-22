package test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"strings"
	"testing"
	"time"

	"github.com/danmalgi-project/danmalgi-chat-server/internal/domain"
	"github.com/danmalgi-project/danmalgi-chat-server/internal/manager"
	"github.com/danmalgi-project/danmalgi-chat-server/internal/repository"
	repositorymocks "github.com/danmalgi-project/danmalgi-chat-server/internal/repository/mocks"
	"github.com/danmalgi-project/danmalgi-chat-server/internal/usecase"
	usecasemocks "github.com/danmalgi-project/danmalgi-chat-server/internal/usecase/mocks"
	"github.com/danmalgi-project/danmalgi-chat-server/pkg/generator"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var testUser = &domain.User{ID: 1, Name: "TestUser"}

func newChatService(
	t *testing.T,
	dmRepo repository.DirectMessageRepository,
	fileRepo repository.FileRepository,
	pushUsecase usecase.PushUsecase,
) usecase.ChatUsecase {
	t.Helper()
	return newChatServiceWithPresence(t, dmRepo, fileRepo, pushUsecase, defaultPresence(t))
}

func newChatServiceWithPresence(
	t *testing.T,
	dmRepo repository.DirectMessageRepository,
	fileRepo repository.FileRepository,
	pushUsecase usecase.PushUsecase,
	presence usecase.PresenceUsecase,
) usecase.ChatUsecase {
	t.Helper()
	return usecase.NewChatChatService(nil, pushUsecase, nil, dmRepo, nil, fileRepo, manager.NewMessageQueueManager(), presence)
}

// strictPresence는 Join/Leave만 허용한다. OnlineElsewhere 기대는 테스트가 직접 건다.
func strictPresence(t *testing.T) *usecasemocks.MockPresenceUsecase {
	t.Helper()
	presence := usecasemocks.NewMockPresenceUsecase(t)
	presence.EXPECT().Join(mock.Anything).Return().Maybe()
	presence.EXPECT().Leave(mock.Anything).Return().Maybe()
	return presence
}

// defaultPresence는 다른 인스턴스에 접속한 유저가 없는 상태다.
func defaultPresence(t *testing.T) *usecasemocks.MockPresenceUsecase {
	t.Helper()
	presence := strictPresence(t)
	presence.EXPECT().OnlineElsewhere(mock.Anything, mock.Anything).Return(map[int64]struct{}{}, nil).Maybe()
	return presence
}

// stubMembers는 채널 멤버 기기 목록 조회를 devices로 고정한다.
func stubMembers(pushMock *usecasemocks.MockPushUsecaser, channelID int64, devices ...*domain.Device) {
	pushMock.EXPECT().
		GetChannelDevices(mock.Anything, channelID).
		Return(devices, nil)
}

func stubDM(channelID int64, content, filepath string) *domain.DirectMessage {
	return &domain.DirectMessage{
		ChannelID: channelID, UserID: "1", ID: 999,
		Content: content, Filepath: filepath, CreatedAt: time.Now(),
	}
}

func makeJPEG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 10, 10))
	img.Set(0, 0, color.RGBA{255, 0, 0, 255})
	var buf bytes.Buffer
	require.NoError(t, jpeg.Encode(&buf, img, nil))
	return buf.Bytes()
}

func makeMP4(t *testing.T) []byte {
	t.Helper()
	buf := make([]byte, 12)
	binary.BigEndian.PutUint32(buf[0:4], 12)
	copy(buf[4:8], "ftyp")
	copy(buf[8:12], "mp41")
	return buf
}

func makeWebP(t *testing.T) []byte {
	t.Helper()
	buf := make([]byte, 20)
	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], 12)
	copy(buf[8:12], "WEBP")
	copy(buf[12:16], "VP8 ")
	binary.LittleEndian.PutUint32(buf[16:20], 0)
	return buf
}

// Case 1: 이미지 파일 포함 메시지 전송 성공 (JPEG → WebP 변환)
func TestSendMessage_WithImage_Success(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}
	fileMock := repositorymocks.NewMockFileRepository(t)
	pushMock := usecasemocks.NewMockPushUsecaser(t)

	fileKey := "abc123.webp"
	presignedURL := "https://r2.example.com/abc123.webp?X-Amz-Signature=abc"

	fileMock.EXPECT().
		Upload(mock.Anything, mock.AnythingOfType("[]uint8"), "image/webp", mock.MatchedBy(func(name string) bool {
			return strings.HasSuffix(name, ".webp")
		})).
		Return(fileKey, nil)
	dmMock.On("Create", mock.Anything, int64(1), "1", "hello", fileKey).
		Return(stubDM(1, "hello", fileKey), nil)
	fileMock.EXPECT().
		GetPresignedURL(mock.Anything, fileKey).
		Return(presignedURL, nil)
	stubMembers(pushMock, 1)

	sut := newChatService(t, dmMock, fileMock, pushMock)
	err := sut.SendMessage(context.Background(), testUser, 1, makeJPEG(t), "hello")

	require.NoError(t, err)
	dmMock.AssertExpectations(t)
}

// Case 2: 동영상 파일 포함 메시지 전송 성공 (변환 없이 그대로)
func TestSendMessage_WithVideo_Success(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}
	fileMock := repositorymocks.NewMockFileRepository(t)
	pushMock := usecasemocks.NewMockPushUsecaser(t)

	fileData := makeMP4(t)
	fileKey := "abc123.mp4"
	presignedURL := "https://r2.example.com/abc123.mp4?X-Amz-Signature=abc"

	fileMock.EXPECT().
		Upload(mock.Anything, fileData, "video/mp4", mock.AnythingOfType("string")).
		Return(fileKey, nil)
	dmMock.On("Create", mock.Anything, int64(1), "1", "", fileKey).
		Return(stubDM(1, "", fileKey), nil)
	fileMock.EXPECT().
		GetPresignedURL(mock.Anything, fileKey).
		Return(presignedURL, nil)
	stubMembers(pushMock, 1)

	sut := newChatService(t, dmMock, fileMock, pushMock)
	err := sut.SendMessage(context.Background(), testUser, 1, fileData, "")

	require.NoError(t, err)
	dmMock.AssertExpectations(t)
}

// Case 4: 파일 크기 초과 (이미지 10MB) → INVALID_INPUT error, DB 저장 미수행
func TestSendMessage_FileTooLarge(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}
	fileMock := repositorymocks.NewMockFileRepository(t)
	pushMock := usecasemocks.NewMockPushUsecaser(t)

	largeFile := make([]byte, 11*1024*1024) // 11MB
	copy(largeFile[0:3], []byte{0xFF, 0xD8, 0xFF})

	sut := newChatService(t, dmMock, fileMock, pushMock)
	err := sut.SendMessage(context.Background(), testUser, 1, largeFile, "hi")

	require.Error(t, err)
	customErr, ok := err.(*domain.CustomError)
	require.True(t, ok)
	assert.Equal(t, domain.INVALID_INPUT, customErr.StatusCode)
	dmMock.AssertNotCalled(t, "Create")
}

// Case 5: R2 업로드 실패 → error 반환, DB 저장 미수행
func TestSendMessage_UploadFailed(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}
	fileMock := repositorymocks.NewMockFileRepository(t)
	pushMock := usecasemocks.NewMockPushUsecaser(t)

	fileMock.EXPECT().
		Upload(mock.Anything, mock.AnythingOfType("[]uint8"), "image/webp", mock.AnythingOfType("string")).
		Return("", errors.New("r2 connection error"))

	sut := newChatService(t, dmMock, fileMock, pushMock)
	err := sut.SendMessage(context.Background(), testUser, 1, makeJPEG(t), "hi")

	require.Error(t, err)
	dmMock.AssertNotCalled(t, "Create")
}

// Case 6: 파일 없는 경우 — Upload 미호출, DB 저장 정상 수행
func TestSendMessage_WithoutFile(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}
	fileMock := repositorymocks.NewMockFileRepository(t)
	pushMock := usecasemocks.NewMockPushUsecaser(t)

	dmMock.On("Create", mock.Anything, int64(1), "1", "hello", "").
		Return(stubDM(1, "hello", ""), nil)
	stubMembers(pushMock, 1)

	sut := newChatService(t, dmMock, fileMock, pushMock)
	err := sut.SendMessage(context.Background(), testUser, 1, nil, "hello")

	require.NoError(t, err)
	dmMock.AssertExpectations(t)
}

func makePDF(t *testing.T) []byte {
	t.Helper()
	return []byte("%PDF-1.4 fake content padding to fill bytes")
}

// GetPreviousMessages: DB에 저장된 key를 presigned URL로 치환해서 반환한다.
func TestGetPreviousMessages_PresignsStoredKey(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}
	fileMock := repositorymocks.NewMockFileRepository(t)
	userMock := usecasemocks.NewMockUserUsecase(t)

	withFile := stubDM(1, "with file", "abc123.webp")
	withoutFile := stubDM(1, "no file", "")

	dmMock.On("FindAllByChannelIdWithPagination", mock.Anything, int64(1), mock.Anything, int32(20)).
		Return([]*domain.DirectMessage{withFile, withoutFile}, nil)
	userMock.EXPECT().
		GetUsersByIDs(mock.Anything, mock.Anything).
		Return(map[string]*domain.User{"1": testUser}, nil)
	fileMock.EXPECT().
		GetPresignedURL(mock.Anything, "abc123.webp").
		Return("https://r2.example.com/abc123.webp?X-Amz-Signature=abc", nil)

	sut := usecase.NewChatChatService(nil, nil, userMock, dmMock, nil, fileMock, manager.NewMessageQueueManager(), usecasemocks.NewMockPresenceUsecase(t))
	result, err := sut.GetPreviousMessages(context.Background(), 1, nil, 20)

	require.NoError(t, err)
	dms := result.Keys()
	require.Len(t, dms, 2)
	assert.Equal(t, "https://r2.example.com/abc123.webp?X-Amz-Signature=abc", dms[0].Filepath)
	assert.Empty(t, dms[1].Filepath)
	dmMock.AssertExpectations(t)
}

// Case: PDF 파일 포함 메시지 전송 성공
func TestSendMessage_WithGenericFile_Success(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}
	fileMock := repositorymocks.NewMockFileRepository(t)
	pushMock := usecasemocks.NewMockPushUsecaser(t)

	fileData := makePDF(t)
	fileKey := "abc123.pdf"
	presignedURL := "https://r2.example.com/abc123.pdf?X-Amz-Signature=abc"

	fileMock.EXPECT().
		Upload(mock.Anything, fileData, "application/pdf", mock.AnythingOfType("string")).
		Return(fileKey, nil)
	dmMock.On("Create", mock.Anything, int64(1), "1", "report", fileKey).
		Return(stubDM(1, "report", fileKey), nil)
	fileMock.EXPECT().
		GetPresignedURL(mock.Anything, fileKey).
		Return(presignedURL, nil)
	stubMembers(pushMock, 1)

	sut := newChatService(t, dmMock, fileMock, pushMock)
	err := sut.SendMessage(context.Background(), testUser, 1, fileData, "report")

	require.NoError(t, err)
	dmMock.AssertExpectations(t)
}

// Case 8: image/webp 원본 → 변환 없이 그대로 업로드
func TestSendMessage_AlreadyWebP_NotConverted(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}
	fileMock := repositorymocks.NewMockFileRepository(t)
	pushMock := usecasemocks.NewMockPushUsecaser(t)

	fileData := makeWebP(t)
	fileKey := "abc123.webp"
	presignedURL := "https://r2.example.com/abc123.webp?X-Amz-Signature=abc"

	fileMock.EXPECT().
		Upload(mock.Anything, fileData, "image/webp", mock.AnythingOfType("string")).
		Return(fileKey, nil)
	dmMock.On("Create", mock.Anything, int64(1), "1", "", fileKey).
		Return(stubDM(1, "", fileKey), nil)
	fileMock.EXPECT().
		GetPresignedURL(mock.Anything, fileKey).
		Return(presignedURL, nil)
	stubMembers(pushMock, 1)

	sut := newChatService(t, dmMock, fileMock, pushMock)
	err := sut.SendMessage(context.Background(), testUser, 1, fileData, "")

	require.NoError(t, err)
}

// Case: 일반 파일 크기 초과 (50MB) → INVALID_INPUT error
func TestSendMessage_GenericFileTooLarge(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}
	fileMock := repositorymocks.NewMockFileRepository(t)
	pushMock := usecasemocks.NewMockPushUsecaser(t)

	largeFile := make([]byte, 51*1024*1024)
	copy(largeFile, []byte("%PDF-1.4"))

	sut := newChatService(t, dmMock, fileMock, pushMock)
	err := sut.SendMessage(context.Background(), testUser, 1, largeFile, "")

	require.Error(t, err)
	customErr, ok := err.(*domain.CustomError)
	require.True(t, ok)
	assert.Equal(t, domain.INVALID_INPUT, customErr.StatusCode)
	dmMock.AssertNotCalled(t, "Create")
}

// Case: PDF 파일 업로드 시 .pdf 확장자 생성
func TestSendMessage_WithPDF_CorrectExtension(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}
	fileMock := repositorymocks.NewMockFileRepository(t)
	pushMock := usecasemocks.NewMockPushUsecaser(t)

	fileData := makePDF(t)
	fileKey := "abc123.pdf"
	presignedURL := "https://r2.example.com/abc123.pdf?X-Amz-Signature=abc"

	fileMock.EXPECT().
		Upload(mock.Anything, fileData, "application/pdf", mock.MatchedBy(func(name string) bool {
			return strings.HasSuffix(name, ".pdf")
		})).
		Return(fileKey, nil)
	dmMock.On("Create", mock.Anything, int64(1), "1", "", fileKey).
		Return(stubDM(1, "", fileKey), nil)
	fileMock.EXPECT().
		GetPresignedURL(mock.Anything, fileKey).
		Return(presignedURL, nil)
	stubMembers(pushMock, 1)

	sut := newChatService(t, dmMock, fileMock, pushMock)
	err := sut.SendMessage(context.Background(), testUser, 1, fileData, "")

	require.NoError(t, err)
}

// ModifyMessage: DB에 저장된 key를 broadcast 전에 presigned URL로 치환한다.
func TestModifyMessage_PresignsStoredKey(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}
	fileMock := repositorymocks.NewMockFileRepository(t)
	pushMock := usecasemocks.NewMockPushUsecaser(t)

	fileKey := "abc123.webp"

	dmMock.On("Update", mock.Anything, int64(1), int64(999), "edited").Return(nil)
	dmMock.On("FindByChannelIDAndMessageID", mock.Anything, int64(1), int64(999)).
		Return(stubDM(1, "edited", fileKey), nil)
	fileMock.EXPECT().
		GetPresignedURL(mock.Anything, fileKey).
		Return("https://r2.example.com/abc123.webp?X-Amz-Signature=abc", nil)
	stubMembers(pushMock, 1)

	sut := newChatService(t, dmMock, fileMock, pushMock)
	err := sut.ModifyMessage(context.Background(), testUser, 1, 999, "edited")

	require.NoError(t, err)
	dmMock.AssertExpectations(t)
}

// ModifyMessage: 파일이 없는 메시지는 presign을 호출하지 않는다.
func TestModifyMessage_WithoutFile_SkipsPresign(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}
	fileMock := repositorymocks.NewMockFileRepository(t)
	pushMock := usecasemocks.NewMockPushUsecaser(t)

	dmMock.On("Update", mock.Anything, int64(1), int64(999), "edited").Return(nil)
	dmMock.On("FindByChannelIDAndMessageID", mock.Anything, int64(1), int64(999)).
		Return(stubDM(1, "edited", ""), nil)
	stubMembers(pushMock, 1)

	sut := newChatService(t, dmMock, fileMock, pushMock)
	err := sut.ModifyMessage(context.Background(), testUser, 1, 999, "edited")

	require.NoError(t, err)
	fileMock.AssertNotCalled(t, "GetPresignedURL", mock.Anything, mock.Anything)
	dmMock.AssertExpectations(t)
}

// ModifyMessage: presign 실패 시 에러를 전파한다.
func TestModifyMessage_PresignFailed_ReturnsError(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}
	fileMock := repositorymocks.NewMockFileRepository(t)

	fileKey := "abc123.webp"

	dmMock.On("Update", mock.Anything, int64(1), int64(999), "edited").Return(nil)
	dmMock.On("FindByChannelIDAndMessageID", mock.Anything, int64(1), int64(999)).
		Return(stubDM(1, "edited", fileKey), nil)
	fileMock.EXPECT().
		GetPresignedURL(mock.Anything, fileKey).
		Return("", errors.New("presign failed"))

	sut := newChatService(t, dmMock, fileMock, nil)
	err := sut.ModifyMessage(context.Background(), testUser, 1, 999, "edited")

	require.Error(t, err)
	dmMock.AssertExpectations(t)
}

// --- broadcast payload 검증 ---
//
// presign 호출 여부만 검증하면, presign을 호출하고 에러 전파도 하지만 반환된 URL을
// 버리는 구현도 테스트를 통과한다. 아래 테스트는 presign 결과가 실제로
// broadcast payload에 실리는지까지 확인한다.

const testDeviceID = "test-device"

// newSubscribedChatService는 testUser 기기의 구독까지 완료된 서비스와 수신 큐를 돌려준다.
func newSubscribedChatService(
	t *testing.T,
	dmRepo repository.DirectMessageRepository,
	fileRepo repository.FileRepository,
	pushUsecase usecase.PushUsecase,
) (usecase.ChatUsecase, <-chan domain.Message) {
	t.Helper()

	sut := newChatService(t, dmRepo, fileRepo, pushUsecase)

	subscription := sut.Subscribe(testUser.ID, testDeviceID)
	t.Cleanup(func() { sut.Unsubscribe(subscription) })

	return sut, subscription.Messages
}

func requireBroadcast(t *testing.T, ch <-chan domain.Message) domain.Message {
	t.Helper()

	select {
	case msg := <-ch:
		return msg
	case <-time.After(time.Second):
		t.Fatal("broadcast 메시지를 수신하지 못했다")
		return domain.Message{}
	}
}

func requireNoBroadcast(t *testing.T, ch <-chan domain.Message) {
	t.Helper()

	select {
	case msg := <-ch:
		t.Fatalf("broadcast 메시지를 받으면 안 된다: %+v", msg)
	default:
	}
}

type pushCall struct {
	message *domain.Message
	devices []*domain.Device
}

// expectPush는 SendPushMessage 호출(비동기)을 받아 돌려주는 채널을 등록한다.
func expectPush(pushMock *usecasemocks.MockPushUsecaser) <-chan pushCall {
	pushed := make(chan pushCall, 1)
	pushMock.EXPECT().
		SendPushMessage(mock.Anything, mock.Anything, mock.Anything).
		Run(func(_ context.Context, message *domain.Message, devices []*domain.Device) {
			pushed <- pushCall{message: message, devices: devices}
		}).
		Return(nil).Once()
	return pushed
}

func requirePush(t *testing.T, pushed <-chan pushCall) pushCall {
	t.Helper()

	select {
	case p := <-pushed:
		return p
	case <-time.After(time.Second):
		t.Fatal("push 호출을 수신하지 못했다")
		return pushCall{}
	}
}

func device(userID int64, deviceID string) *domain.Device {
	token := "fcm-" + deviceID
	return &domain.Device{UserId: userID, DeviceId: deviceID, FcmToken: &token}
}

// SendMessage: presign 결과 URL이 broadcast/push payload의 Filepath에 실린다.
func TestSendMessage_BroadcastCarriesPresignedURL(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}
	fileMock := repositorymocks.NewMockFileRepository(t)
	pushMock := usecasemocks.NewMockPushUsecaser(t)

	fileKey := "abc123.webp"
	presignedURL := "https://r2.example.com/abc123.webp?X-Amz-Signature=abc"

	fileMock.EXPECT().
		Upload(mock.Anything, mock.AnythingOfType("[]uint8"), "image/webp", mock.AnythingOfType("string")).
		Return(fileKey, nil)
	dmMock.On("Create", mock.Anything, int64(1), "1", "hello", fileKey).
		Return(stubDM(1, "hello", fileKey), nil)
	fileMock.EXPECT().
		GetPresignedURL(mock.Anything, fileKey).
		Return(presignedURL, nil)
	stubMembers(pushMock, 1, device(testUser.ID, testDeviceID), device(2, "offline-device"))
	pushed := expectPush(pushMock)

	sut, ch := newSubscribedChatService(t, dmMock, fileMock, pushMock)
	require.NoError(t, sut.SendMessage(context.Background(), testUser, 1, makeJPEG(t), "hello"))

	msg := requireBroadcast(t, ch)
	assert.Equal(t, presignedURL, msg.Filepath, "broadcast payload에 presigned URL이 실려야 한다")

	p := requirePush(t, pushed)
	assert.Equal(t, presignedURL, p.message.Filepath, "push payload에 presigned URL이 실려야 한다")
}

// SendMessage: 첨부 파일이 없으면 broadcast payload의 Filepath도 비어있다.
func TestSendMessage_WithoutFile_BroadcastHasEmptyFilepath(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}
	fileMock := repositorymocks.NewMockFileRepository(t)
	pushMock := usecasemocks.NewMockPushUsecaser(t)

	dmMock.On("Create", mock.Anything, int64(1), "1", "hello", "").
		Return(stubDM(1, "hello", ""), nil)
	stubMembers(pushMock, 1)

	sut, ch := newSubscribedChatService(t, dmMock, fileMock, pushMock)
	require.NoError(t, sut.SendMessage(context.Background(), testUser, 1, nil, "hello"))

	msg := requireBroadcast(t, ch)
	assert.Empty(t, msg.Filepath)
	fileMock.AssertNotCalled(t, "GetPresignedURL", mock.Anything, mock.Anything)
}

// ModifyMessage: presign 결과 URL이 broadcast payload의 Filepath에 실린다.
func TestModifyMessage_BroadcastCarriesPresignedURL(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}
	fileMock := repositorymocks.NewMockFileRepository(t)
	pushMock := usecasemocks.NewMockPushUsecaser(t)

	fileKey := "abc123.webp"
	presignedURL := "https://r2.example.com/abc123.webp?X-Amz-Signature=abc"

	dmMock.On("Update", mock.Anything, int64(1), int64(999), "edited").Return(nil)
	dmMock.On("FindByChannelIDAndMessageID", mock.Anything, int64(1), int64(999)).
		Return(stubDM(1, "edited", fileKey), nil)
	fileMock.EXPECT().
		GetPresignedURL(mock.Anything, fileKey).
		Return(presignedURL, nil)
	stubMembers(pushMock, 1)

	sut, ch := newSubscribedChatService(t, dmMock, fileMock, pushMock)
	require.NoError(t, sut.ModifyMessage(context.Background(), testUser, 1, 999, "edited"))

	msg := requireBroadcast(t, ch)
	assert.Equal(t, presignedURL, msg.Filepath, "broadcast payload에 presigned URL이 실려야 한다")
	assert.Equal(t, "edited", msg.Content)
}

// ModifyMessage: 첨부 파일이 없으면 broadcast payload의 Filepath도 비어있다.
func TestModifyMessage_WithoutFile_BroadcastHasEmptyFilepath(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}
	fileMock := repositorymocks.NewMockFileRepository(t)
	pushMock := usecasemocks.NewMockPushUsecaser(t)

	dmMock.On("Update", mock.Anything, int64(1), int64(999), "edited").Return(nil)
	dmMock.On("FindByChannelIDAndMessageID", mock.Anything, int64(1), int64(999)).
		Return(stubDM(1, "edited", ""), nil)
	stubMembers(pushMock, 1)

	sut, ch := newSubscribedChatService(t, dmMock, fileMock, pushMock)
	require.NoError(t, sut.ModifyMessage(context.Background(), testUser, 1, 999, "edited"))

	msg := requireBroadcast(t, ch)
	assert.Empty(t, msg.Filepath)
	fileMock.AssertNotCalled(t, "GetPresignedURL", mock.Anything, mock.Anything)
}

// --- 유저 단위 스트림 / FCM 분기 ---

// 한 구독으로 유저가 속한 모든 채널의 메시지를 받는다.
func TestSubscribe_ReceivesMessagesFromAllMemberChannels(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}
	pushMock := usecasemocks.NewMockPushUsecaser(t)
	receiver := &domain.User{ID: 2, Name: "Receiver"}

	dmMock.On("Create", mock.Anything, int64(10), "1", "in-10", "").Return(stubDM(10, "in-10", ""), nil)
	dmMock.On("Create", mock.Anything, int64(20), "1", "in-20", "").Return(stubDM(20, "in-20", ""), nil)
	stubMembers(pushMock, 10, device(testUser.ID, "sender-device"), device(receiver.ID, "receiver-device"))
	stubMembers(pushMock, 20, device(testUser.ID, "sender-device"), device(receiver.ID, "receiver-device"))

	sut := newChatService(t, dmMock, nil, pushMock)
	subscription := sut.Subscribe(receiver.ID, "receiver-device")
	t.Cleanup(func() { sut.Unsubscribe(subscription) })

	require.NoError(t, sut.SendMessage(context.Background(), testUser, 10, nil, "in-10"))
	require.NoError(t, sut.SendMessage(context.Background(), testUser, 20, nil, "in-20"))

	first := requireBroadcast(t, subscription.Messages)
	second := requireBroadcast(t, subscription.Messages)
	assert.Equal(t, int64(10), first.ChannelId)
	assert.Equal(t, int64(20), second.ChannelId)
	pushMock.AssertNotCalled(t, "SendPushMessage", mock.Anything, mock.Anything, mock.Anything)
}

// 유저의 기기 하나가 스트림으로 받으면 그 유저의 다른 기기에도 FCM을 보내지 않는다.
func TestSendMessage_UserStreamConnected_SkipsPushToOtherDevices(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}
	pushMock := usecasemocks.NewMockPushUsecaser(t)
	receiver := &domain.User{ID: 2, Name: "Receiver"}

	dmMock.On("Create", mock.Anything, int64(1), "1", "hello", "").Return(stubDM(1, "hello", ""), nil)
	stubMembers(pushMock, 1, device(testUser.ID, "sender-device"), device(receiver.ID, "phone"), device(receiver.ID, "tablet"))

	sut := newChatService(t, dmMock, nil, pushMock)
	subscription := sut.Subscribe(receiver.ID, "phone")
	t.Cleanup(func() { sut.Unsubscribe(subscription) })

	require.NoError(t, sut.SendMessage(context.Background(), testUser, 1, nil, "hello"))

	assert.Equal(t, "hello", requireBroadcast(t, subscription.Messages).Content)
	pushMock.AssertNotCalled(t, "SendPushMessage", mock.Anything, mock.Anything, mock.Anything)
}

// 스트림으로 하나도 받지 못한 유저의 기기에만 FCM을 보낸다.
func TestSendMessage_PushOnlyToUsersWithoutAnyStream(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}
	pushMock := usecasemocks.NewMockPushUsecaser(t)

	// 발신자 기기는 스트림이 없어도 대상에서 빠진다.
	sender := device(testUser.ID, "sender-device")
	aPhone, aTablet := device(2, "a-phone"), device(2, "a-tablet")
	bPhone, bTablet := device(3, "b-phone"), device(3, "b-tablet")

	dmMock.On("Create", mock.Anything, int64(1), "1", "hello", "").Return(stubDM(1, "hello", ""), nil)
	stubMembers(pushMock, 1, sender, aPhone, aTablet, bPhone, bTablet)
	pushed := expectPush(pushMock)

	sut := newChatService(t, dmMock, nil, pushMock)
	subscription := sut.Subscribe(2, "a-phone")
	t.Cleanup(func() { sut.Unsubscribe(subscription) })

	require.NoError(t, sut.SendMessage(context.Background(), testUser, 1, nil, "hello"))

	requireBroadcast(t, subscription.Messages)

	p := requirePush(t, pushed)
	assert.ElementsMatch(t, []*domain.Device{bPhone, bTablet}, p.devices)
}

// 수신자 기기가 모두 스트림을 물고 있으면 FCM을 호출하지 않는다.
func TestSendMessage_AllDevicesConnected_SkipsPush(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}
	pushMock := usecasemocks.NewMockPushUsecaser(t)

	dmMock.On("Create", mock.Anything, int64(1), "1", "hello", "").Return(stubDM(1, "hello", ""), nil)
	stubMembers(pushMock, 1, device(testUser.ID, testDeviceID), device(2, "receiver-device"))

	sut, ch := newSubscribedChatService(t, dmMock, nil, pushMock)
	receiver := sut.Subscribe(2, "receiver-device")
	t.Cleanup(func() { sut.Unsubscribe(receiver) })

	require.NoError(t, sut.SendMessage(context.Background(), testUser, 1, nil, "hello"))

	requireBroadcast(t, ch)
	requireBroadcast(t, receiver.Messages)
	pushMock.AssertNotCalled(t, "SendPushMessage", mock.Anything, mock.Anything, mock.Anything)
}

// 채널 멤버가 아닌 유저의 스트림에는 메시지가 가지 않는다.
func TestSendMessage_NonMemberNotDelivered(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}
	pushMock := usecasemocks.NewMockPushUsecaser(t)

	dmMock.On("Create", mock.Anything, int64(1), "1", "hello", "").Return(stubDM(1, "hello", ""), nil)
	stubMembers(pushMock, 1, device(testUser.ID, testDeviceID))

	sut := newChatService(t, dmMock, nil, pushMock)
	outsider := sut.Subscribe(99, "outsider-device")
	t.Cleanup(func() { sut.Unsubscribe(outsider) })

	require.NoError(t, sut.SendMessage(context.Background(), testUser, 1, nil, "hello"))

	requireNoBroadcast(t, outsider.Messages)
}

// stubMembersFailed는 채널 멤버 기기 목록 조회를 실패시킨다.
func stubMembersFailed(pushMock *usecasemocks.MockPushUsecaser, channelID int64) {
	pushMock.EXPECT().
		GetChannelDevices(mock.Anything, channelID).
		Return(nil, errors.New("device store error"))
}

// 메시지가 저장된 뒤 기기 조회가 실패해도 성공으로 응답한다. 에러를 주면 클라이언트 재전송으로 메시지가 중복된다.
// 발신자 스트림에는 전달하고, 다른 멤버 스트림과 FCM은 건너뛴다.
func TestSendMessage_GetChannelDevicesFailed_DeliversToSenderOnly(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}
	pushMock := usecasemocks.NewMockPushUsecaser(t)

	dmMock.On("Create", mock.Anything, int64(1), "1", "hello", "").Return(stubDM(1, "hello", ""), nil)
	stubMembersFailed(pushMock, 1)

	sut, senderCh := newSubscribedChatService(t, dmMock, nil, pushMock)
	receiver := sut.Subscribe(2, "receiver-device")
	t.Cleanup(func() { sut.Unsubscribe(receiver) })

	require.NoError(t, sut.SendMessage(context.Background(), testUser, 1, nil, "hello"))

	assert.Equal(t, "hello", requireBroadcast(t, senderCh).Content)
	requireNoBroadcast(t, receiver.Messages)
	dmMock.AssertNumberOfCalls(t, "Create", 1)
	pushMock.AssertNotCalled(t, "SendPushMessage", mock.Anything, mock.Anything, mock.Anything)
}

// 수정이 저장된 뒤 기기 조회가 실패해도 성공으로 응답하고 발신자에게는 전달한다.
func TestModifyMessage_GetChannelDevicesFailed_DeliversToSenderOnly(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}
	pushMock := usecasemocks.NewMockPushUsecaser(t)

	dmMock.On("Update", mock.Anything, int64(1), int64(999), "edited").Return(nil)
	dmMock.On("FindByChannelIDAndMessageID", mock.Anything, int64(1), int64(999)).Return(stubDM(1, "edited", ""), nil)
	stubMembersFailed(pushMock, 1)

	sut, senderCh := newSubscribedChatService(t, dmMock, nil, pushMock)

	require.NoError(t, sut.ModifyMessage(context.Background(), testUser, 1, 999, "edited"))

	assert.Equal(t, "edited", requireBroadcast(t, senderCh).Content)
}

// 삭제가 저장된 뒤 기기 조회가 실패해도 성공으로 응답하고 발신자에게는 전달한다.
func TestDeleteMessage_GetChannelDevicesFailed_DeliversToSenderOnly(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}
	pushMock := usecasemocks.NewMockPushUsecaser(t)

	dmMock.On("Delete", mock.Anything, int64(1), int64(999)).Return(nil)
	stubMembersFailed(pushMock, 1)

	sut, senderCh := newSubscribedChatService(t, dmMock, nil, pushMock)

	require.NoError(t, sut.DeleteMessage(context.Background(), testUser.ID, 1, 999))

	assert.Equal(t, int64(999), requireBroadcast(t, senderCh).MessageId)
}

// 요청 ctx가 이미 취소돼도 기기 조회는 취소되지 않은 ctx로 해서 멤버에게 전달한다.
func TestSendMessage_RequestContextCanceled_StillDelivers(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}
	pushMock := usecasemocks.NewMockPushUsecaser(t)

	dmMock.On("Create", mock.Anything, int64(1), "1", "hello", "").Return(stubDM(1, "hello", ""), nil)
	pushMock.EXPECT().
		GetChannelDevices(mock.MatchedBy(func(ctx context.Context) bool { return ctx.Err() == nil }), int64(1)).
		Return([]*domain.Device{device(testUser.ID, testDeviceID), device(2, "receiver-device")}, nil)

	sut := newChatService(t, dmMock, nil, pushMock)
	receiver := sut.Subscribe(2, "receiver-device")
	t.Cleanup(func() { sut.Unsubscribe(receiver) })

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	require.NoError(t, sut.SendMessage(ctx, testUser, 1, nil, "hello"))

	assert.Equal(t, "hello", requireBroadcast(t, receiver.Messages).Content)
}

// 구독을 해제하면 더 이상 스트림으로 받지 않고 FCM 대상이 된다.
func TestUnsubscribe_DeviceBecomesPushTarget(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}
	pushMock := usecasemocks.NewMockPushUsecaser(t)

	receiverDevice := device(2, "receiver-device")
	dmMock.On("Create", mock.Anything, int64(1), "1", "hello", "").Return(stubDM(1, "hello", ""), nil)
	stubMembers(pushMock, 1, receiverDevice)
	pushed := expectPush(pushMock)

	sut := newChatService(t, dmMock, nil, pushMock)
	subscription := sut.Subscribe(2, "receiver-device")
	sut.Unsubscribe(subscription)

	require.NoError(t, sut.SendMessage(context.Background(), testUser, 1, nil, "hello"))

	p := requirePush(t, pushed)
	assert.Equal(t, []*domain.Device{receiverDevice}, p.devices)
}

// DeleteMessage: 삭제 이벤트를 채널 멤버 스트림에 전달하고 FCM은 보내지 않는다.
func TestDeleteMessage_DeliversToMembersWithoutPush(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}
	pushMock := usecasemocks.NewMockPushUsecaser(t)

	dmMock.On("Delete", mock.Anything, int64(1), int64(999)).Return(nil)
	stubMembers(pushMock, 1, device(testUser.ID, testDeviceID), device(2, "offline-device"))

	sut, ch := newSubscribedChatService(t, dmMock, nil, pushMock)
	require.NoError(t, sut.DeleteMessage(context.Background(), testUser.ID, 1, 999))

	msg := requireBroadcast(t, ch)
	assert.Equal(t, int64(1), msg.ChannelId)
	assert.Equal(t, int64(999), msg.MessageId)
	pushMock.AssertNotCalled(t, "SendPushMessage", mock.Anything, mock.Anything, mock.Anything)
	dmMock.AssertExpectations(t)
}

// DeleteMessage: DB 삭제 실패 시 전달하지 않고 에러를 전파한다.
func TestDeleteMessage_RepositoryFailed_ReturnsError(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}
	pushMock := usecasemocks.NewMockPushUsecaser(t)

	dmMock.On("Delete", mock.Anything, int64(1), int64(999)).Return(errors.New("db error"))

	sut, ch := newSubscribedChatService(t, dmMock, nil, pushMock)
	require.Error(t, sut.DeleteMessage(context.Background(), testUser.ID, 1, 999))

	requireNoBroadcast(t, ch)
}

// --- 다른 인스턴스 접속 상태(Redis presence) ---

// 이 인스턴스에서 못 받았어도 다른 인스턴스에 접속한 유저에게는 FCM을 보내지 않는다.
func TestSendMessage_RemoteOnlineUser_SkipsPush(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}
	pushMock := usecasemocks.NewMockPushUsecaser(t)
	presence := strictPresence(t)

	dmMock.On("Create", mock.Anything, int64(1), "1", "hello", "").Return(stubDM(1, "hello", ""), nil)
	stubMembers(pushMock, 1, device(2, "phone"))
	presence.EXPECT().OnlineElsewhere(mock.Anything, []int64{2}).Return(map[int64]struct{}{2: {}}, nil)

	sut := newChatServiceWithPresence(t, dmMock, nil, pushMock, presence)
	require.NoError(t, sut.SendMessage(context.Background(), testUser, 1, nil, "hello"))

	pushMock.AssertNotCalled(t, "SendPushMessage", mock.Anything, mock.Anything, mock.Anything)
}

// presence 조회가 실패하면 fail-open — 이 인스턴스 기준 미접속 유저에게 FCM을 보낸다.
func TestSendMessage_PresenceLookupFailed_PushesAnyway(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}
	pushMock := usecasemocks.NewMockPushUsecaser(t)
	presence := strictPresence(t)

	receiverDevice := device(2, "phone")
	dmMock.On("Create", mock.Anything, int64(1), "1", "hello", "").Return(stubDM(1, "hello", ""), nil)
	stubMembers(pushMock, 1, receiverDevice)
	presence.EXPECT().OnlineElsewhere(mock.Anything, mock.Anything).Return(nil, errors.New("redis down"))
	pushed := expectPush(pushMock)

	sut := newChatServiceWithPresence(t, dmMock, nil, pushMock, presence)
	require.NoError(t, sut.SendMessage(context.Background(), testUser, 1, nil, "hello"))

	p := requirePush(t, pushed)
	assert.Equal(t, []*domain.Device{receiverDevice}, p.devices)
}

// 이 인스턴스에서 스트림으로 받은 유저와 발신자는 Redis에 묻지 않는다.
func TestSendMessage_LocallyStreamedUsers_NotLookedUp(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}
	pushMock := usecasemocks.NewMockPushUsecaser(t)
	presence := strictPresence(t)

	dmMock.On("Create", mock.Anything, int64(1), "1", "hello", "").Return(stubDM(1, "hello", ""), nil)
	stubMembers(pushMock, 1, device(testUser.ID, "sender-device"), device(2, "a-phone"), device(3, "b-phone"), device(3, "b-tablet"))
	presence.EXPECT().OnlineElsewhere(mock.Anything, []int64{3}).Return(map[int64]struct{}{}, nil)
	pushed := expectPush(pushMock)

	sut := newChatServiceWithPresence(t, dmMock, nil, pushMock, presence)
	subscription := sut.Subscribe(2, "a-phone")
	t.Cleanup(func() { sut.Unsubscribe(subscription) })

	require.NoError(t, sut.SendMessage(context.Background(), testUser, 1, nil, "hello"))

	requireBroadcast(t, subscription.Messages)
	requirePush(t, pushed)
}

// 수신자가 모두 이 인스턴스에서 받았으면 Redis를 조회하지 않는다.
func TestSendMessage_AllStreamedLocally_SkipsLookup(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}
	pushMock := usecasemocks.NewMockPushUsecaser(t)
	presence := strictPresence(t)

	dmMock.On("Create", mock.Anything, int64(1), "1", "hello", "").Return(stubDM(1, "hello", ""), nil)
	stubMembers(pushMock, 1, device(testUser.ID, "sender-device"), device(2, "phone"))

	sut := newChatServiceWithPresence(t, dmMock, nil, pushMock, presence)
	receiver := sut.Subscribe(2, "phone")
	t.Cleanup(func() { sut.Unsubscribe(receiver) })

	require.NoError(t, sut.SendMessage(context.Background(), testUser, 1, nil, "hello"))

	requireBroadcast(t, receiver.Messages)
	presence.AssertNotCalled(t, "OnlineElsewhere", mock.Anything, mock.Anything)
	pushMock.AssertNotCalled(t, "SendPushMessage", mock.Anything, mock.Anything, mock.Anything)
}

// 스트림이 없는 기기가 발신자 기기뿐이면 FCM을 호출하지 않는다.
func TestSendMessage_OnlySenderDeviceOffline_SkipsPush(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}
	pushMock := usecasemocks.NewMockPushUsecaser(t)
	presence := strictPresence(t)

	dmMock.On("Create", mock.Anything, int64(1), "1", "hello", "").Return(stubDM(1, "hello", ""), nil)
	stubMembers(pushMock, 1, device(testUser.ID, "sender-phone"), device(testUser.ID, "sender-tablet"), device(2, "phone"))

	sut := newChatServiceWithPresence(t, dmMock, nil, pushMock, presence)
	receiver := sut.Subscribe(2, "phone")
	t.Cleanup(func() { sut.Unsubscribe(receiver) })

	require.NoError(t, sut.SendMessage(context.Background(), testUser, 1, nil, "hello"))

	requireBroadcast(t, receiver.Messages)
	presence.AssertNotCalled(t, "OnlineElsewhere", mock.Anything, mock.Anything)
	pushMock.AssertNotCalled(t, "SendPushMessage", mock.Anything, mock.Anything, mock.Anything)
}

// 수정은 FCM을 보내지 않으므로 Redis도 조회하지 않는다.
func TestModifyMessage_DoesNotLookUpPresence(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}
	pushMock := usecasemocks.NewMockPushUsecaser(t)
	presence := strictPresence(t)

	dmMock.On("Update", mock.Anything, int64(1), int64(999), "edited").Return(nil)
	dmMock.On("FindByChannelIDAndMessageID", mock.Anything, int64(1), int64(999)).Return(stubDM(1, "edited", ""), nil)
	stubMembers(pushMock, 1, device(2, "offline-device"))

	sut := newChatServiceWithPresence(t, dmMock, nil, pushMock, presence)
	require.NoError(t, sut.ModifyMessage(context.Background(), testUser, 1, 999, "edited"))

	presence.AssertNotCalled(t, "OnlineElsewhere", mock.Anything, mock.Anything)
}

// 삭제는 FCM을 보내지 않으므로 Redis도 조회하지 않는다.
func TestDeleteMessage_DoesNotLookUpPresence(t *testing.T) {
	dmMock := &repositorymocks.DirectMessageRepository{}
	pushMock := usecasemocks.NewMockPushUsecaser(t)
	presence := strictPresence(t)

	dmMock.On("Delete", mock.Anything, int64(1), int64(999)).Return(nil)
	stubMembers(pushMock, 1, device(2, "offline-device"))

	sut := newChatServiceWithPresence(t, dmMock, nil, pushMock, presence)
	require.NoError(t, sut.DeleteMessage(context.Background(), testUser.ID, 1, 999))

	presence.AssertNotCalled(t, "OnlineElsewhere", mock.Anything, mock.Anything)
}

// Join은 큐가 만들어진 뒤에 불린다. 이 인스턴스의 판정은 큐만 보므로 기록 전 틈이 판정에 새지 않는다.
func TestSubscribe_JoinsAfterQueueCreated(t *testing.T) {
	m := manager.NewMessageQueueManager()
	presence := usecasemocks.NewMockPresenceUsecase(t)
	presence.EXPECT().Join(mock.Anything).
		Run(func(s *domain.Subscription) {
			assert.Contains(t, m.Subscriptions(), domain.Subscription{ID: s.ID, UserID: 2, DeviceID: "phone"})
		}).
		Return().Once()
	presence.EXPECT().Leave(mock.Anything).Return().Maybe()

	sut := usecase.NewChatChatService(nil, nil, nil, nil, nil, nil, m, presence)
	subscription := sut.Subscribe(2, "phone")
	t.Cleanup(func() { sut.Unsubscribe(subscription) })
}

// Unsubscribe는 큐를 지운 뒤 자기 구독의 Redis 기록을 지운다.
func TestUnsubscribe_Leaves(t *testing.T) {
	m := manager.NewMessageQueueManager()
	presence := usecasemocks.NewMockPresenceUsecase(t)
	presence.EXPECT().Join(mock.Anything).Return().Maybe()

	sut := usecase.NewChatChatService(nil, nil, nil, nil, nil, nil, m, presence)
	subscription := sut.Subscribe(2, "phone")

	presence.EXPECT().Leave(subscription).
		Run(func(*domain.Subscription) { assert.Empty(t, m.Subscriptions()) }).
		Return().Once()

	sut.Unsubscribe(subscription)
}

// --- MarkAsRead ---

func newMarkAsReadService(cursorRepo repository.ReadCursorRepository) usecase.ChatUsecase {
	return usecase.NewChatChatService(nil, nil, nil, nil, cursorRepo, nil, manager.NewMessageQueueManager(), nil)
}

func TestMarkAsRead_NoCursor_Upserts(t *testing.T) {
	cursorMock := repositorymocks.NewMockReadCursorRepository(t)
	messageID := generator.Node.Generate().Int64()

	cursorMock.EXPECT().Find(mock.Anything, int64(1), int64(100)).Return(0, false, nil)
	cursorMock.EXPECT().Upsert(mock.Anything, int64(1), int64(100), messageID).Return(nil)

	err := newMarkAsReadService(cursorMock).MarkAsRead(context.Background(), 1, 100, messageID)
	require.NoError(t, err)
}

func TestMarkAsRead_Forward_Upserts(t *testing.T) {
	cursorMock := repositorymocks.NewMockReadCursorRepository(t)
	messageID := generator.Node.Generate().Int64()

	cursorMock.EXPECT().Find(mock.Anything, int64(1), int64(100)).Return(messageID-1, true, nil)
	cursorMock.EXPECT().Upsert(mock.Anything, int64(1), int64(100), messageID).Return(nil)

	err := newMarkAsReadService(cursorMock).MarkAsRead(context.Background(), 1, 100, messageID)
	require.NoError(t, err)
}

// 읽은 위치는 앞으로만 간다. 같거나 이전 ID 는 쓰지 않는다.
func TestMarkAsRead_SameOrBackward_Skips(t *testing.T) {
	messageID := generator.Node.Generate().Int64()

	for _, current := range []int64{messageID, messageID + 1} {
		cursorMock := repositorymocks.NewMockReadCursorRepository(t)
		cursorMock.EXPECT().Find(mock.Anything, int64(1), int64(100)).Return(current, true, nil)

		err := newMarkAsReadService(cursorMock).MarkAsRead(context.Background(), 1, 100, messageID)
		require.NoError(t, err)
		cursorMock.AssertNotCalled(t, "Upsert", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	}
}

func TestMarkAsRead_FutureID_Rejected(t *testing.T) {
	cursorMock := repositorymocks.NewMockReadCursorRepository(t)
	future := generator.MinIDAt(time.Now().Add(time.Hour))

	err := newMarkAsReadService(cursorMock).MarkAsRead(context.Background(), 1, 100, future)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestMarkAsRead_InvalidIDs_Rejected(t *testing.T) {
	cursorMock := repositorymocks.NewMockReadCursorRepository(t)
	sut := newMarkAsReadService(cursorMock)

	assert.Equal(t, codes.InvalidArgument, status.Code(sut.MarkAsRead(context.Background(), 1, 0, 1)))
	assert.Equal(t, codes.InvalidArgument, status.Code(sut.MarkAsRead(context.Background(), 1, 100, 0)))
	assert.Equal(t, codes.InvalidArgument, status.Code(sut.MarkAsRead(context.Background(), 1, 100, -1)))
}

func TestMarkAsRead_RepositoryError_Propagates(t *testing.T) {
	messageID := generator.Node.Generate().Int64()
	findErr := errors.New("find failed")
	upsertErr := errors.New("upsert failed")

	cursorMock := repositorymocks.NewMockReadCursorRepository(t)
	cursorMock.EXPECT().Find(mock.Anything, int64(1), int64(100)).Return(0, false, findErr)
	assert.ErrorIs(t, newMarkAsReadService(cursorMock).MarkAsRead(context.Background(), 1, 100, messageID), findErr)

	cursorMock = repositorymocks.NewMockReadCursorRepository(t)
	cursorMock.EXPECT().Find(mock.Anything, int64(1), int64(100)).Return(0, false, nil)
	cursorMock.EXPECT().Upsert(mock.Anything, int64(1), int64(100), messageID).Return(upsertErr)
	assert.ErrorIs(t, newMarkAsReadService(cursorMock).MarkAsRead(context.Background(), 1, 100, messageID), upsertErr)
}
