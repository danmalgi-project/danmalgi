package manager

import (
	"sync"

	"github.com/danmalgi-project/danmalgi-chat-server/internal/domain"
	"github.com/google/uuid"
)

const queueSize = 100

// DeviceKey는 메시지 큐를 식별하는 (유저, 기기) 쌍이다.
type DeviceKey struct {
	UserID   int64
	DeviceID string
}

type subscriber struct {
	id string
	ch chan domain.Message
}

// MessageQueueManager는 ReceiveMessage 스트림을 물고 있는 기기의 큐를 관리한다.
// 이 맵에 있는 기기가 이 인스턴스의 "온라인"이며, 스트림 전달과 이 인스턴스 접속분 FCM 판정의 근거다.
// 다른 인스턴스에 접속한 유저는 Redis presence로 판정한다. (usecase.PresenceUsecase)
//
// 큐 close는 Lock 안에서만, send는 RLock 안에서만 한다. 그래서 닫힌 큐에 send하는 일이 없다.
type MessageQueueManager struct {
	mutex  sync.RWMutex
	closed bool
	queues map[int64]map[string]*subscriber // userID → deviceID → subscriber
}

func NewMessageQueueManager() *MessageQueueManager {
	return &MessageQueueManager{
		queues: make(map[int64]map[string]*subscriber),
	}
}

// Add는 기기의 큐를 새로 만든다. 같은 기기의 기존 큐가 있으면 닫고 교체한다.
// CloseAll 이후에는 이미 닫힌 큐를 돌려준다.
func (m *MessageQueueManager) Add(userID int64, deviceID string) *domain.Subscription {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	sub := &subscriber{id: uuid.NewString(), ch: make(chan domain.Message, queueSize)}

	if m.closed {
		close(sub.ch)
	} else {
		devices, ok := m.queues[userID]
		if !ok {
			devices = make(map[string]*subscriber)
			m.queues[userID] = devices
		}

		if prev, ok := devices[deviceID]; ok {
			close(prev.ch)
		}
		devices[deviceID] = sub
	}

	return &domain.Subscription{
		ID:       sub.id,
		UserID:   userID,
		DeviceID: deviceID,
		Messages: sub.ch,
	}
}

// Del은 구독을 제거한다. 같은 기기의 더 새로운 구독이 이미 자리를 차지했으면 아무것도 하지 않는다.
func (m *MessageQueueManager) Del(subscription *domain.Subscription) {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	m.remove(subscription.UserID, subscription.DeviceID, subscription.ID)
}

// Deliver는 userIDs의 연결된 모든 기기 큐에 메시지를 넣고, 넣은 기기 목록을 돌려준다.
// 큐가 가득 찬 기기는 구독을 끊고(evict) 반환 목록에서 뺀다.
// 같은 유저의 다른 기기도 받지 못했으면 그 유저의 기기가 FCM 대상이 된다. (domain.PushTargets)
func (m *MessageQueueManager) Deliver(userIDs []int64, message domain.Message) map[DeviceKey]struct{} {
	delivered := make(map[DeviceKey]struct{})
	full := make(map[DeviceKey]string)

	m.mutex.RLock()
	for _, userID := range userIDs {
		for deviceID, sub := range m.queues[userID] {
			key := DeviceKey{UserID: userID, DeviceID: deviceID}
			select {
			case sub.ch <- message:
				delivered[key] = struct{}{}
			default:
				full[key] = sub.id
			}
		}
	}
	m.mutex.RUnlock()

	if len(full) > 0 {
		m.mutex.Lock()
		for key, id := range full {
			m.remove(key.UserID, key.DeviceID, id)
		}
		m.mutex.Unlock()
	}

	return delivered
}

// Subscriptions는 현재 열린 구독의 스냅샷을 돌려준다. Messages는 채우지 않는다.
// Redis presence 갱신과 종료 시 정리에 쓴다.
func (m *MessageQueueManager) Subscriptions() []domain.Subscription {
	m.mutex.RLock()
	defer m.mutex.RUnlock()

	subscriptions := make([]domain.Subscription, 0)
	for userID, devices := range m.queues {
		for deviceID, sub := range devices {
			subscriptions = append(subscriptions, domain.Subscription{ID: sub.id, UserID: userID, DeviceID: deviceID})
		}
	}

	return subscriptions
}

// CloseAll은 모든 큐를 닫는다. 서버 종료 시 열린 스트림을 정상 종료시키기 위해 쓴다.
func (m *MessageQueueManager) CloseAll() {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	m.closed = true
	for _, devices := range m.queues {
		for _, sub := range devices {
			close(sub.ch)
		}
	}
	m.queues = make(map[int64]map[string]*subscriber)
}

// remove는 소유자(subscriptionID)가 일치할 때만 큐를 닫고 지운다. Lock을 잡은 상태에서 호출한다.
func (m *MessageQueueManager) remove(userID int64, deviceID, subscriptionID string) {
	devices, ok := m.queues[userID]
	if !ok {
		return
	}

	sub, ok := devices[deviceID]
	if !ok || sub.id != subscriptionID {
		return
	}

	close(sub.ch)
	delete(devices, deviceID)

	if len(devices) == 0 {
		delete(m.queues, userID)
	}
}
