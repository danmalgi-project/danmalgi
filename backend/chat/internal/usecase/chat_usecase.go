package usecase

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/danmalgi-project/danmalgi-chat-server/internal/domain"
	"github.com/danmalgi-project/danmalgi-chat-server/internal/manager"
	"github.com/danmalgi-project/danmalgi-chat-server/internal/repository"
	"github.com/danmalgi-project/danmalgi-chat-server/pkg/collections"
	"github.com/danmalgi-project/danmalgi-chat-server/pkg/fileutil"
	chatv1 "github.com/danmalgi-project/danmalgi-chat-server/pkg/gen/public/chat/v1"
	"github.com/danmalgi-project/danmalgi-chat-server/pkg/generator"
	"github.com/danmalgi-project/danmalgi-chat-server/pkg/imageutil"
	"github.com/danmalgi-project/danmalgi-chat-server/pkg/util/ctxutil"
	"github.com/gocql/gocql"
	"github.com/pkg/errors"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type ChatUsecase interface {
	SendMessage(ctx context.Context, user *domain.User, channelID int64, file []byte, content string) error
	Subscribe(userID int64, deviceID string) *domain.Subscription
	Unsubscribe(subscription *domain.Subscription)
	GetPreviousMessages(ctx context.Context, channelID int64, messageID *int64, limit int32) (*collections.OrderedMap[*domain.DirectMessage, *domain.User], error)
	ModifyMessage(ctx context.Context, user *domain.User, channelID, messageID int64, content string) error
	DeleteMessage(ctx context.Context, userID, channelID, messageID int64) error
	MarkAsRead(ctx context.Context, userID, channelID, messageID int64) error
}

type ChatUseaseImpl struct {
	session                 *gocql.Session
	pushUsecase             PushUsecase
	userUsecase             UserUsecase
	directMessageRepository repository.DirectMessageRepository
	readCursorRepository    repository.ReadCursorRepository
	fileRepository          repository.FileRepository
	messageQueueManager     *manager.MessageQueueManager
	presenceUsecase         PresenceUsecase
}

// presenceLookupTimeout은 FCM 판정 때 Redis presence 조회의 상한이다. 메시지 전송 동기 경로라 짧게 둔다.
const presenceLookupTimeout = 300 * time.Millisecond

// deviceLookupTimeout은 전달 대상(채널 멤버 기기) 조회의 상한이다. 캐시 미스면 device_store gRPC를 거친다.
const deviceLookupTimeout = 3 * time.Second

// readCursorMaxClockSkew는 MarkAsRead가 받아들이는 message_id 시각의 미래 허용치다.
// 읽은 위치는 앞으로만 가므로, 먼 미래 ID가 한 번 들어가면 그 채널은 되돌릴 수 없이 0으로 고정된다.
const readCursorMaxClockSkew = time.Minute

func NewChatChatService(
	session *gocql.Session,
	pushUsecase PushUsecase,
	userUsecase UserUsecase,
	directMessageRepository repository.DirectMessageRepository,
	readCursorRepository repository.ReadCursorRepository,
	fileRepository repository.FileRepository,
	messageQueueManager *manager.MessageQueueManager,
	presenceUsecase PresenceUsecase,
) *ChatUseaseImpl {
	return &ChatUseaseImpl{
		session:                 session,
		pushUsecase:             pushUsecase,
		userUsecase:             userUsecase,
		directMessageRepository: directMessageRepository,
		readCursorRepository:    readCursorRepository,
		fileRepository:          fileRepository,
		messageQueueManager:     messageQueueManager,
		presenceUsecase:         presenceUsecase,
	}
}

// resolveFileURL은 DB에 저장된 key(path)를 조회 시점의 presigned URL로 변환한다.
// key가 비어있으면(첨부 파일 없음) 빈 문자열을 반환한다.
//
// 응답/broadcast에 파일을 내려주는 모든 경로는 이 헬퍼를 거쳐야 한다.
// DB에는 key만 저장하므로, 치환을 누락하면 클라이언트가 URL 대신 key를 받는다.
func (c *ChatUseaseImpl) resolveFileURL(ctx context.Context, key string) (string, error) {
	if key == "" {
		return "", nil
	}

	return c.fileRepository.GetPresignedURL(ctx, key)
}

// Subscribe는 기기 단위 구독을 연다. 유저가 속한 모든 채널의 메시지가 이 구독으로 들어온다.
// 구독이 열려 있는 동안 이 유저의 모든 기기가 FCM 대상에서 빠진다. 다른 인스턴스에서 온 메시지도 마찬가지다.
//
// 큐를 먼저 만들고 Redis에 기록한다. 이 인스턴스의 판정은 큐만 보므로 기록 전 틈이 판정에 새지 않는다.
func (c *ChatUseaseImpl) Subscribe(userID int64, deviceID string) *domain.Subscription {
	subscription := c.messageQueueManager.Add(userID, deviceID)
	c.presenceUsecase.Join(subscription)
	return subscription
}

func (c *ChatUseaseImpl) Unsubscribe(subscription *domain.Subscription) {
	c.messageQueueManager.Del(subscription)
	c.presenceUsecase.Leave(subscription)
}

// deliver는 채널 멤버 중 이 인스턴스에서 스트림을 물고 있는 기기에 메시지를 넣고,
// 채널 멤버 기기 목록과 스트림으로 받은 유저 집합을 돌려준다.
// actorID는 기기 목록에 없더라도 자신의 스트림으로 메시지를 돌려받는다.
//
// 메시지는 이미 저장된 뒤라 실패를 호출자에게 돌려주지 않는다. 에러를 받은 클라이언트가 재전송하면 메시지가 중복된다.
// 기기 목록 조회가 실패하면 로그만 남기고 발신자에게만 전달한다. 다른 멤버는 GetPreviousMessages로 따라잡는다.
// 조회는 요청 ctx 취소와 분리한다. 응답 직전에 클라이언트가 끊어도 전달은 끝까지 한다.
func (c *ChatUseaseImpl) deliver(ctx context.Context, channelID, actorID int64, message domain.Message) ([]*domain.Device, map[int64]struct{}) {
	lookupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), deviceLookupTimeout)
	defer cancel()

	devices, err := c.pushUsecase.GetChannelDevices(lookupCtx, channelID)
	if err != nil {
		log.Printf("channel devices lookup failed, delivering to sender only: channel=%d message=%d: %v", channelID, message.MessageId, err)
		devices = nil
	}

	memberIDs := []int64{actorID}
	for _, d := range devices {
		if !slices.Contains(memberIDs, d.UserId) {
			memberIDs = append(memberIDs, d.UserId)
		}
	}

	delivered := c.messageQueueManager.Deliver(memberIDs, message)

	streamedUserIDs := make(map[int64]struct{}, len(delivered))
	for key := range delivered {
		streamedUserIDs[key.UserID] = struct{}{}
	}

	return devices, streamedUserIDs
}

// pushTargets는 FCM 대상 기기를 고른다. (domain.PushTargets)
// 이 인스턴스에서 스트림으로 받은 유저와 발신자를 뺀 나머지만 Redis에 물어, 다른 인스턴스에 접속한 유저도 뺀다.
// 발신자는 접속 여부와 무관하게 자기 메시지의 FCM을 받지 않으므로 온라인으로 취급해 대상에서 뺀다.
// 조회가 실패하면 fail-open — 중복 알림이 유실보다 낫다.
func (c *ChatUseaseImpl) pushTargets(ctx context.Context, devices []*domain.Device, streamedUserIDs map[int64]struct{}, actorID int64) []*domain.Device {
	online := make(map[int64]struct{}, len(streamedUserIDs)+1)
	for id := range streamedUserIDs {
		online[id] = struct{}{}
	}
	online[actorID] = struct{}{}

	candidates := make([]int64, 0)
	for _, d := range devices {
		if _, ok := online[d.UserId]; ok || slices.Contains(candidates, d.UserId) {
			continue
		}
		candidates = append(candidates, d.UserId)
	}

	if len(candidates) == 0 {
		return domain.PushTargets(devices, online)
	}

	lookupCtx, cancel := context.WithTimeout(ctx, presenceLookupTimeout)
	defer cancel()

	remote, err := c.presenceUsecase.OnlineElsewhere(lookupCtx, candidates)
	if err != nil {
		log.Printf("presence lookup failed, pushing anyway: %v", err)
		return domain.PushTargets(devices, online)
	}

	for id := range remote {
		online[id] = struct{}{}
	}

	return domain.PushTargets(devices, online)
}

func (c *ChatUseaseImpl) SendMessage(ctx context.Context, user *domain.User, channelID int64, file []byte, content string) error {
	fileKey := ""
	contentType := ""

	if len(file) > 0 {
		contentType = http.DetectContentType(file)

		if err := fileutil.ValidateFile(file, contentType); err != nil {
			return err
		}

		uploadData := file
		uploadContentType := contentType

		if strings.HasPrefix(contentType, "image/") && contentType != "image/webp" {
			img := imageutil.NewImage(file, contentType)
			converted, err := img.ToWebP()
			if err != nil {
				return domain.NewError(errors.WithStack(err), domain.INTERNAL, "failed to convert image to webp")
			}
			uploadData = converted.Data
			uploadContentType = converted.ContentType
		}

		key, err := c.fileRepository.Upload(ctx, uploadData, uploadContentType, fileutil.GenerateFilename(uploadContentType))
		if err != nil {
			return err
		}
		fileKey = key
	}

	// DB에는 key(path)만 저장한다.
	dm, err := c.directMessageRepository.Create(c.session, channelID, fmt.Sprintf("%d", user.ID), content, fileKey)
	if err != nil {
		return err
	}

	filepath, err := c.resolveFileURL(ctx, dm.Filepath)
	if err != nil {
		return err
	}

	message := domain.Message{
		ChannelId:   dm.ChannelID,
		MessageId:   dm.ID,
		Content:     dm.Content,
		Filepath:    filepath,
		ContentType: contentType,
		User:        *user,
		CreatedAt:   dm.CreatedAt,
		UpdatedAt:   dm.UpdatedAt,
		Status:      int32(chatv1.MessageStatus_NONE),
	}

	devices, streamedUserIDs := c.deliver(ctx, channelID, user.ID, message)

	if offline := c.pushTargets(ctx, devices, streamedUserIDs, user.ID); len(offline) > 0 {
		go func() {
			if err := c.pushUsecase.SendPushMessage(ctxutil.WithBearerToken(ctx), &message, offline); err != nil {
				log.Printf("push failed: channel=%d message=%d: %v", message.ChannelId, message.MessageId, err)
			}
		}()
	}

	return nil
}

func (c *ChatUseaseImpl) GetPreviousMessages(ctx context.Context, channelID int64, messageID *int64, limit int32) (*collections.OrderedMap[*domain.DirectMessage, *domain.User], error) {
	directMessages, err := c.directMessageRepository.FindAllByChannelIdWithPagination(c.session, channelID, messageID, limit)
	if err != nil {
		return nil, err
	}

	userIds := make([]string, 0)
	for _, dm := range directMessages {
		if slices.Contains(userIds, dm.UserID) {
			continue
		}
		userIds = append(userIds, dm.UserID)
	}

	if len(userIds) == 0 {
		return collections.NewOrderedMap[*domain.DirectMessage, *domain.User](), nil
	}

	userMap, err := c.userUsecase.GetUsersByIDs(ctx, userIds)
	if err != nil {
		return nil, err
	}

	directMessageMap := collections.NewOrderedMap[*domain.DirectMessage, *domain.User]()
	for _, dm := range directMessages {
		url, err := c.resolveFileURL(ctx, dm.Filepath)
		if err != nil {
			return nil, err
		}
		dm.Filepath = url

		directMessageMap.Set(dm, userMap[dm.UserID])
	}

	return directMessageMap, nil
}

// 본인 메시지만 수정은 client에서 처리
func (c *ChatUseaseImpl) ModifyMessage(ctx context.Context, user *domain.User, channelID, messageID int64, content string) error {
	// FindByChannelIDAndMessageID 실패시 롤백 X
	// 비즈니스상 업데이트를 굳이 롤백하지 않아도 될것 같음
	if err := c.directMessageRepository.Update(c.session, channelID, messageID, content); err != nil {
		return err
	}

	// 업데이트된 메시지 조회 및 해당 유저가 작성한 메시지인지 확인 -> 에러처리 추가
	dm, err := c.directMessageRepository.FindByChannelIDAndMessageID(c.session, channelID, messageID)
	if err != nil {
		return err
	}

	filepath, err := c.resolveFileURL(ctx, dm.Filepath)
	if err != nil {
		return err
	}

	message := domain.Message{
		ChannelId: dm.ChannelID,
		MessageId: dm.ID,
		Content:   content,
		Filepath:  filepath,
		User:      *user,
		CreatedAt: dm.CreatedAt,
		UpdatedAt: dm.UpdatedAt,
		Status:    int32(chatv1.MessageStatus_MODIFIED),
	}

	// 수정·삭제는 스트림으로만 알리고 FCM은 보내지 않는다.
	c.deliver(ctx, channelID, user.ID, message)
	return nil
}

func (c *ChatUseaseImpl) DeleteMessage(ctx context.Context, userID, channelID, messageID int64) error {
	if err := c.directMessageRepository.Delete(c.session, channelID, messageID); err != nil {
		return err
	}

	message := domain.Message{
		ChannelId: channelID,
		MessageId: messageID,
		Status:    int32(chatv1.MessageStatus_DELETED),
	}

	c.deliver(ctx, channelID, userID, message)
	return nil
}

// MarkAsRead는 channelID에서 userID의 읽은 위치를 messageID로 옮긴다.
// 읽은 위치는 앞으로만 이동하며, 기존 위치 이하의 messageID는 무시한다.
// 같은 유저의 기기가 동시에 호출하면 위치가 잠시 뒤로 갈 수 있다. 다음 호출에서 바로잡힌다.
func (c *ChatUseaseImpl) MarkAsRead(ctx context.Context, userID, channelID, messageID int64) error {
	if channelID <= 0 || messageID <= 0 {
		return status.Errorf(codes.InvalidArgument, "invalid channel_id or message_id: %d, %d", channelID, messageID)
	}
	if generator.TimeOf(messageID).After(time.Now().Add(readCursorMaxClockSkew)) {
		return status.Errorf(codes.InvalidArgument, "message_id is in the future: %d", messageID)
	}

	current, ok, err := c.readCursorRepository.Find(c.session, userID, channelID)
	if err != nil {
		return err
	}
	if ok && messageID <= current {
		return nil
	}

	return c.readCursorRepository.Upsert(c.session, userID, channelID, messageID)
}
