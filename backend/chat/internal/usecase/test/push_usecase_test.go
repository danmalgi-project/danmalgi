package test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"firebase.google.com/go/v4/messaging"
	"github.com/danmalgi-project/danmalgi-chat-server/internal/domain"
	"github.com/danmalgi-project/danmalgi-chat-server/internal/usecase"
	"github.com/danmalgi-project/danmalgi-chat-server/internal/usecase/mocks"
	device_storev1 "github.com/danmalgi-project/danmalgi-chat-server/pkg/gen/private/device_store/v1"
	"github.com/go-redis/redismock/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const channelID int64 = 100

func allKey() string { return "channel:100:all_users" }

func marshalDevice(t *testing.T, d *domain.Device) string {
	t.Helper()
	b, err := json.Marshal(d)
	require.NoError(t, err)
	return string(b)
}

// ─── GetChannelDevices ──────────────────────────────────────────────────────

// Case 1: all_users cache hit → 캐시의 전체 디바이스 반환, API 미호출
func TestGetChannelDevices_CacheHit_ReturnsAllDevices(t *testing.T) {
	db, redisMock := redismock.NewClientMock()
	deviceClient := mocks.NewMockDeviceStoreServiceClient(t)

	fcmToken := "token-b"
	devices := []*domain.Device{
		{UserId: 1, DeviceId: "device-A"},
		{UserId: 2, DeviceId: "device-B", FcmToken: &fcmToken},
	}
	members := make([]string, len(devices))
	for i, d := range devices {
		members[i] = marshalDevice(t, d)
	}
	redisMock.ExpectSMembers(allKey()).SetVal(members)

	sut := usecase.NewPushUsecase(db, nil, deviceClient, nil)
	result, err := sut.GetChannelDevices(context.Background(), channelID)

	require.NoError(t, err)
	assert.ElementsMatch(t, devices, result)
	assert.NoError(t, redisMock.ExpectationsWereMet())
}

// Case 2: all_users cache miss → GetChannelDevices API 호출 후 SADD+EXPIRE
func TestGetChannelDevices_CacheMiss_CallsAPIAndCaches(t *testing.T) {
	db, redisMock := redismock.NewClientMock()
	deviceClient := mocks.NewMockDeviceStoreServiceClient(t)

	fcmToken := "token-b"
	redisMock.ExpectSMembers(allKey()).SetVal([]string{})
	deviceClient.EXPECT().
		GetChannelDevices(context.Background(), &device_storev1.GetChannelDevicesRequest{ChannelId: channelID}).
		Return(&device_storev1.GetChannelDevicesResponse{Devices: []*device_storev1.Device{
			{UserId: 1, DeviceId: "device-A", FcmToken: ""},
			{UserId: 2, DeviceId: "device-B", FcmToken: fcmToken},
		}}, nil)

	deviceA := &domain.Device{UserId: 1, DeviceId: "device-A", FcmToken: nil}
	deviceB := &domain.Device{UserId: 2, DeviceId: "device-B", FcmToken: &fcmToken}
	redisMock.ExpectTxPipeline()
	redisMock.ExpectSAdd(allKey(), marshalDevice(t, deviceA), marshalDevice(t, deviceB)).SetVal(2)
	redisMock.ExpectExpire(allKey(), 10*time.Minute).SetVal(true)
	redisMock.ExpectTxPipelineExec()

	sut := usecase.NewPushUsecase(db, nil, deviceClient, nil)
	result, err := sut.GetChannelDevices(context.Background(), channelID)

	require.NoError(t, err)
	assert.Equal(t, []*domain.Device{deviceA, deviceB}, result)
	assert.NoError(t, redisMock.ExpectationsWereMet())
}

// Case 3: cache miss, API도 빈 결과 → SADD 미호출, 빈 슬라이스 반환
func TestGetChannelDevices_CacheMissEmptyChannel_ReturnsEmpty(t *testing.T) {
	db, redisMock := redismock.NewClientMock()
	deviceClient := mocks.NewMockDeviceStoreServiceClient(t)

	redisMock.ExpectSMembers(allKey()).SetVal([]string{})
	deviceClient.EXPECT().
		GetChannelDevices(context.Background(), &device_storev1.GetChannelDevicesRequest{ChannelId: channelID}).
		Return(&device_storev1.GetChannelDevicesResponse{Devices: []*device_storev1.Device{}}, nil)

	sut := usecase.NewPushUsecase(db, nil, deviceClient, nil)
	result, err := sut.GetChannelDevices(context.Background(), channelID)

	require.NoError(t, err)
	assert.Empty(t, result)
	assert.NoError(t, redisMock.ExpectationsWereMet())
}

// Case 4: Redis SMEMBERS 오류 → error 전파
func TestGetChannelDevices_RedisError_ReturnsError(t *testing.T) {
	db, redisMock := redismock.NewClientMock()
	deviceClient := mocks.NewMockDeviceStoreServiceClient(t)

	redisMock.ExpectSMembers(allKey()).SetErr(errors.New("redis connection error"))

	sut := usecase.NewPushUsecase(db, nil, deviceClient, nil)
	result, err := sut.GetChannelDevices(context.Background(), channelID)

	require.Error(t, err)
	assert.Nil(t, result)
	assert.NoError(t, redisMock.ExpectationsWereMet())
}

// Case 5: GetChannelDevices API 오류 → error 전파
func TestGetChannelDevices_APIError_ReturnsError(t *testing.T) {
	db, redisMock := redismock.NewClientMock()
	deviceClient := mocks.NewMockDeviceStoreServiceClient(t)

	redisMock.ExpectSMembers(allKey()).SetVal([]string{})
	deviceClient.EXPECT().
		GetChannelDevices(context.Background(), &device_storev1.GetChannelDevicesRequest{ChannelId: channelID}).
		Return(nil, errors.New("grpc error"))

	sut := usecase.NewPushUsecase(db, nil, deviceClient, nil)
	result, err := sut.GetChannelDevices(context.Background(), channelID)

	require.Error(t, err)
	assert.Nil(t, result)
	assert.NoError(t, redisMock.ExpectationsWereMet())
}

// ─── SendPushMessage ────────────────────────────────────────────────────────

func multicast(tokens []string, title, body, messageID string) *messaging.MulticastMessage {
	return &messaging.MulticastMessage{
		Tokens:       tokens,
		Notification: &messaging.Notification{Title: title, Body: body},
		Data: map[string]string{
			"channel_id": "100",
			"message_id": messageID,
		},
	}
}

// Case 1: 유효한 FcmToken이 있는 기기 → SendEachForMulticast 1회 호출
func TestSendPushMessage_SendsMulticastToGivenDevices(t *testing.T) {
	fcmSender := mocks.NewMockFcmSender(t)

	tokenA := "fcm-token-A"
	tokenB := "fcm-token-B"
	devices := []*domain.Device{
		{UserId: 2, DeviceId: "device-B", FcmToken: &tokenA},
		{UserId: 3, DeviceId: "device-C", FcmToken: &tokenB},
	}
	message := &domain.Message{ChannelId: channelID, MessageId: 42, Content: "안녕하세요", User: domain.User{ID: 1, Name: "Alice"}}

	fcmSender.EXPECT().
		SendEachForMulticast(context.Background(), multicast([]string{tokenA, tokenB}, "Alice", "안녕하세요", "42")).
		Return(&messaging.BatchResponse{SuccessCount: 2}, nil)

	sut := usecase.NewPushUsecase(nil, nil, nil, fcmSender)
	require.NoError(t, sut.SendPushMessage(context.Background(), message, devices))
}

// Case 2: 발신자 본인의 기기는 대상에 있어도 보내지 않는다.
func TestSendPushMessage_ExcludesSenderDevices(t *testing.T) {
	fcmSender := mocks.NewMockFcmSender(t)

	senderToken := "fcm-token-sender"
	otherToken := "fcm-token-other"
	devices := []*domain.Device{
		{UserId: 1, DeviceId: "sender-tablet", FcmToken: &senderToken},
		{UserId: 2, DeviceId: "device-B", FcmToken: &otherToken},
	}
	message := &domain.Message{ChannelId: channelID, MessageId: 7, Content: "hi", User: domain.User{ID: 1, Name: "Alice"}}

	fcmSender.EXPECT().
		SendEachForMulticast(context.Background(), multicast([]string{otherToken}, "Alice", "hi", "7")).
		Return(&messaging.BatchResponse{SuccessCount: 1}, nil)

	sut := usecase.NewPushUsecase(nil, nil, nil, fcmSender)
	require.NoError(t, sut.SendPushMessage(context.Background(), message, devices))
}

// Case 3: 대상 기기가 없음 → SendEachForMulticast 미호출
func TestSendPushMessage_NoDevices_SkipsFCM(t *testing.T) {
	fcmSender := mocks.NewMockFcmSender(t)

	message := &domain.Message{ChannelId: channelID, Content: "hello", User: domain.User{ID: 1}}

	sut := usecase.NewPushUsecase(nil, nil, nil, fcmSender)
	require.NoError(t, sut.SendPushMessage(context.Background(), message, nil))
}

// Case 4: 대상 기기의 FcmToken이 모두 nil/빈 값 → SendEachForMulticast 미호출
func TestSendPushMessage_AllTokensEmpty_SkipsFCM(t *testing.T) {
	fcmSender := mocks.NewMockFcmSender(t)

	empty := ""
	devices := []*domain.Device{
		{UserId: 2, DeviceId: "device-B", FcmToken: nil},
		{UserId: 3, DeviceId: "device-C", FcmToken: &empty},
	}
	message := &domain.Message{ChannelId: channelID, Content: "hello", User: domain.User{ID: 1}}

	sut := usecase.NewPushUsecase(nil, nil, nil, fcmSender)
	require.NoError(t, sut.SendPushMessage(context.Background(), message, devices))
}

// Case 5: SendEachForMulticast 오류 → error 전파
func TestSendPushMessage_FCMError_ReturnsError(t *testing.T) {
	fcmSender := mocks.NewMockFcmSender(t)

	token := "fcm-token-X"
	devices := []*domain.Device{{UserId: 2, DeviceId: "device-B", FcmToken: &token}}
	message := &domain.Message{ChannelId: channelID, MessageId: 10, Content: "hi", User: domain.User{ID: 1, Name: "Bob"}}

	fcmSender.EXPECT().
		SendEachForMulticast(context.Background(), multicast([]string{token}, "Bob", "hi", "10")).
		Return(nil, errors.New("fcm error"))

	sut := usecase.NewPushUsecase(nil, nil, nil, fcmSender)
	require.Error(t, sut.SendPushMessage(context.Background(), message, devices))
}

// Case 6: Content == "", 이미지 첨부 → Body가 "이미지를 보냈습니다."
func TestSendPushMessage_EmptyContent_WithImage_BodyIsImageMessage(t *testing.T) {
	fcmSender := mocks.NewMockFcmSender(t)

	token := "fcm-token-Y"
	devices := []*domain.Device{{UserId: 2, DeviceId: "device-B", FcmToken: &token}}
	message := &domain.Message{
		ChannelId: channelID, MessageId: 99,
		Filepath: "uploads/image.webp", ContentType: "image/webp",
		User: domain.User{ID: 1, Name: "Charlie"},
	}

	fcmSender.EXPECT().
		SendEachForMulticast(context.Background(), multicast([]string{token}, "Charlie", "이미지를 보냈습니다.", "99")).
		Return(&messaging.BatchResponse{SuccessCount: 1}, nil)

	sut := usecase.NewPushUsecase(nil, nil, nil, fcmSender)
	require.NoError(t, sut.SendPushMessage(context.Background(), message, devices))
}

// Case 7: Content == "", 일반 파일 첨부 → Body가 "파일을 보냈습니다."
func TestSendPushMessage_EmptyContent_WithGenericFile_BodyIsFileMessage(t *testing.T) {
	fcmSender := mocks.NewMockFcmSender(t)

	token := "fcm-token-Z"
	devices := []*domain.Device{{UserId: 2, DeviceId: "device-B", FcmToken: &token}}
	message := &domain.Message{
		ChannelId: channelID, MessageId: 101,
		Filepath: "uploads/report.pdf", ContentType: "application/pdf",
		User: domain.User{ID: 1, Name: "Dave"},
	}

	fcmSender.EXPECT().
		SendEachForMulticast(context.Background(), multicast([]string{token}, "Dave", "파일을 보냈습니다.", "101")).
		Return(&messaging.BatchResponse{SuccessCount: 1}, nil)

	sut := usecase.NewPushUsecase(nil, nil, nil, fcmSender)
	require.NoError(t, sut.SendPushMessage(context.Background(), message, devices))
}

// devicesWithTokens는 토큰이 있는 기기 n개를 만든다. 발신자(userID 1)의 기기는 없다.
func devicesWithTokens(n int) ([]*domain.Device, []string) {
	devices := make([]*domain.Device, 0, n)
	tokens := make([]string, 0, n)
	for i := range n {
		token := fmt.Sprintf("fcm-token-%d", i)
		tokens = append(tokens, token)
		devices = append(devices, &domain.Device{UserId: int64(i + 2), DeviceId: fmt.Sprintf("device-%d", i), FcmToken: &token})
	}
	return devices, tokens
}

// Case 8: 토큰이 500개를 넘으면 500개씩 나눠 보낸다. SDK는 한 번에 500개를 넘기면 거절한다.
func TestSendPushMessage_MoreThan500Tokens_SendsInBatches(t *testing.T) {
	fcmSender := mocks.NewMockFcmSender(t)
	devices, tokens := devicesWithTokens(1001)
	message := &domain.Message{ChannelId: channelID, MessageId: 5, Content: "hi", User: domain.User{ID: 1, Name: "Alice"}}

	for _, batch := range [][]string{tokens[:500], tokens[500:1000], tokens[1000:]} {
		fcmSender.EXPECT().
			SendEachForMulticast(context.Background(), multicast(batch, "Alice", "hi", "5")).
			Return(&messaging.BatchResponse{SuccessCount: len(batch)}, nil).
			Once()
	}

	sut := usecase.NewPushUsecase(nil, nil, nil, fcmSender)
	require.NoError(t, sut.SendPushMessage(context.Background(), message, devices))
}

// Case 9: 한 묶음이 실패해도 나머지 묶음은 보내고, 실패는 에러로 돌려준다.
func TestSendPushMessage_OneBatchFails_SendsRestAndReturnsError(t *testing.T) {
	fcmSender := mocks.NewMockFcmSender(t)
	devices, tokens := devicesWithTokens(501)
	message := &domain.Message{ChannelId: channelID, MessageId: 6, Content: "hi", User: domain.User{ID: 1, Name: "Alice"}}

	fcmErr := errors.New("fcm unavailable")
	fcmSender.EXPECT().
		SendEachForMulticast(context.Background(), multicast(tokens[:500], "Alice", "hi", "6")).
		Return(nil, fcmErr).
		Once()
	fcmSender.EXPECT().
		SendEachForMulticast(context.Background(), multicast(tokens[500:], "Alice", "hi", "6")).
		Return(&messaging.BatchResponse{SuccessCount: 1}, nil).
		Once()

	sut := usecase.NewPushUsecase(nil, nil, nil, fcmSender)
	err := sut.SendPushMessage(context.Background(), message, devices)
	require.ErrorIs(t, err, fcmErr)
}
