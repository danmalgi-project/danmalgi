package usecase

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"firebase.google.com/go/v4/messaging"
	"github.com/danmalgi-project/danmalgi-chat-server/internal/domain"
	device_storev1 "github.com/danmalgi-project/danmalgi-chat-server/pkg/gen/private/device_store/v1"
	dm_storev1 "github.com/danmalgi-project/danmalgi-chat-server/pkg/gen/private/dm_store/v1"
	"github.com/redis/go-redis/v9"
)

// fcmMulticastLimit는 멀티캐스트 한 번에 담을 수 있는 토큰 수다.
// Firebase Admin SDK는 이보다 많으면 보내기 전에 에러를 돌려준다.
const fcmMulticastLimit = 500

type PushUsecase interface {
	GetChannelDevices(ctx context.Context, channelID int64) ([]*domain.Device, error)
	SendPushMessage(ctx context.Context, message *domain.Message, devices []*domain.Device) error
}

type FcmSender interface {
	SendEachForMulticast(ctx context.Context, message *messaging.MulticastMessage) (*messaging.BatchResponse, error)
}

type PushUsecaseImpl struct {
	redis        *redis.Client
	dmClient     dm_storev1.DmStoreServiceClient
	deviceClient device_storev1.DeviceStoreServiceClient
	fcmClient    FcmSender
}

func NewPushUsecase(
	redis *redis.Client,
	dmClient dm_storev1.DmStoreServiceClient,
	deviceClient device_storev1.DeviceStoreServiceClient,
	fcmClient FcmSender,
) *PushUsecaseImpl {
	return &PushUsecaseImpl{
		fcmClient:    fcmClient,
		redis:        redis,
		dmClient:     dmClient,
		deviceClient: deviceClient,
	}
}

// GetChannelDevices는 채널 멤버의 모든 기기를 돌려준다.
// channel:{id}:all_users 캐시를 먼저 보고, 없으면 device_store를 호출해 10분간 캐시한다.
func (p *PushUsecaseImpl) GetChannelDevices(ctx context.Context, channelID int64) ([]*domain.Device, error) {
	return p.getAllDevices(ctx, channelID, fmt.Sprintf("channel:%d:all_users", channelID))
}

// SendPushMessage는 devices에 FCM을 보낸다. 대상(스트림이 없는 기기)은 호출자가 정한다.
// 발신자 본인의 기기는 대상에 있어도 보내지 않는다.
// 토큰은 fcmMulticastLimit개씩 나눠 보내고, 한 묶음이 실패해도 나머지는 보낸다. 실패한 묶음의 에러를 모아 돌려준다.
func (p *PushUsecaseImpl) SendPushMessage(ctx context.Context, message *domain.Message, devices []*domain.Device) error {
	tokens := make([]string, 0, len(devices))
	for _, d := range devices {
		if d.UserId == message.User.ID {
			continue
		}
		if d.FcmToken != nil && *d.FcmToken != "" {
			tokens = append(tokens, *d.FcmToken)
		}
	}

	if len(tokens) == 0 {
		return nil
	}

	notification := &messaging.Notification{
		Title: message.User.Name,
		Body:  buildNotificationBody(message),
	}
	data := map[string]string{
		"channel_id": strconv.FormatInt(message.ChannelId, 10),
		"message_id": strconv.FormatInt(message.MessageId, 10),
	}

	var errs []error
	for start := 0; start < len(tokens); start += fcmMulticastLimit {
		batch := tokens[start:min(start+fcmMulticastLimit, len(tokens))]
		batchResp, err := p.fcmClient.SendEachForMulticast(ctx, &messaging.MulticastMessage{
			Tokens:       batch,
			Notification: notification,
			Data:         data,
		})
		if err != nil {
			errs = append(errs, fmt.Errorf("FCM tokens[%d:%d]: %w", start, start+len(batch), err))
			continue
		}
		for i, resp := range batchResp.Responses {
			if !resp.Success {
				log.Printf("FCM SendPushMessage: token[%d] failed: %v", start+i, resp.Error)
			}
		}
	}

	return errors.Join(errs...)
}

func (p *PushUsecaseImpl) getAllDevices(ctx context.Context, channelID int64, key string) ([]*domain.Device, error) {
	members, err := p.redis.SMembers(ctx, key).Result()
	if err != nil {
		return nil, err
	}

	// Cache hit
	if len(members) > 0 {
		devices := make([]*domain.Device, 0, len(members))
		for _, m := range members {
			d := &domain.Device{}
			if err := d.UnmarshalBinary([]byte(m)); err != nil {
				return nil, err
			}
			devices = append(devices, d)
		}
		return devices, nil
	}

	// Cache miss → internal API 호출
	resp, err := p.deviceClient.GetChannelDevices(ctx, &device_storev1.GetChannelDevicesRequest{
		ChannelId: channelID,
	})
	if err != nil {
		return nil, err
	}

	devices := make([]*domain.Device, 0, len(resp.Devices))
	redisMembers := make([]interface{}, 0, len(resp.Devices))
	for _, pd := range resp.Devices {
		var fcmToken *string
		if pd.FcmToken != "" {
			fcmToken = &pd.FcmToken
		}
		d := &domain.Device{
			UserId:   pd.UserId,
			DeviceId: pd.DeviceId,
			FcmToken: fcmToken,
		}
		b, err := d.MarshalBinary()
		if err != nil {
			return nil, err
		}
		redisMembers = append(redisMembers, string(b))
		devices = append(devices, d)
	}

	// Redis SADD + EXPIRE 10m (members가 있는 경우만)
	if len(redisMembers) > 0 {
		pipe := p.redis.TxPipeline()
		pipe.SAdd(ctx, key, redisMembers...)
		pipe.Expire(ctx, key, 10*time.Minute)
		if _, err := pipe.Exec(ctx); err != nil {
			return nil, err
		}
	}

	return devices, nil
}

func buildNotificationBody(message *domain.Message) string {
	if message.Content != "" {
		return message.Content
	}
	if message.Filepath != "" {
		if strings.HasPrefix(message.ContentType, "image/") {
			return "이미지를 보냈습니다."
		}
		return "파일을 보냈습니다."
	}
	return ""
}
