package test

import (
	"sync"
	"testing"

	"github.com/danmalgi-project/danmalgi-chat-server/internal/domain"
	"github.com/danmalgi-project/danmalgi-chat-server/internal/manager"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const queueSize = 100

func requireClosed(t *testing.T, ch <-chan domain.Message) {
	t.Helper()
	for {
		select {
		case _, ok := <-ch:
			if !ok {
				return
			}
		default:
			t.Fatal("큐가 닫혀 있어야 한다")
		}
	}
}

func requireOpen(t *testing.T, ch <-chan domain.Message) {
	t.Helper()
	select {
	case _, ok := <-ch:
		require.True(t, ok, "큐가 열려 있어야 한다")
	default:
	}
}

// --- Add ---

func TestAdd_ReturnsSubscription(t *testing.T) {
	m := manager.NewMessageQueueManager()

	sub := m.Add(1, "device-a")

	require.NotNil(t, sub)
	assert.NotEmpty(t, sub.ID)
	assert.Equal(t, int64(1), sub.UserID)
	assert.Equal(t, "device-a", sub.DeviceID)
	assert.NotNil(t, sub.Messages)
}

func TestAdd_SameDeviceReplacesAndClosesPrevious(t *testing.T) {
	m := manager.NewMessageQueueManager()

	prev := m.Add(1, "device-a")
	next := m.Add(1, "device-a")

	assert.NotEqual(t, prev.ID, next.ID)
	requireClosed(t, prev.Messages)
	requireOpen(t, next.Messages)

	delivered := m.Deliver([]int64{1}, domain.Message{Content: "hello"})
	assert.Len(t, delivered, 1)
	assert.Equal(t, "hello", (<-next.Messages).Content)
}

func TestAdd_DifferentDevicesCoexist(t *testing.T) {
	m := manager.NewMessageQueueManager()

	phone := m.Add(1, "phone")
	tablet := m.Add(1, "tablet")

	m.Deliver([]int64{1}, domain.Message{Content: "hello"})

	assert.Equal(t, "hello", (<-phone.Messages).Content)
	assert.Equal(t, "hello", (<-tablet.Messages).Content)
}

// --- Del ---

func TestDel_RemovesSubscription(t *testing.T) {
	m := manager.NewMessageQueueManager()
	sub := m.Add(1, "device-a")

	m.Del(sub)

	requireClosed(t, sub.Messages)
	assert.Empty(t, m.Deliver([]int64{1}, domain.Message{}))
}

// 이전 스트림이 늦게 종료되며 Del을 불러도 같은 기기의 새 구독은 남아야 한다.
func TestDel_StaleSubscriptionKeepsNew(t *testing.T) {
	m := manager.NewMessageQueueManager()
	prev := m.Add(1, "device-a")
	next := m.Add(1, "device-a")

	m.Del(prev)

	requireOpen(t, next.Messages)
	delivered := m.Deliver([]int64{1}, domain.Message{Content: "hello"})
	assert.Contains(t, delivered, manager.DeviceKey{UserID: 1, DeviceID: "device-a"})
	assert.Equal(t, "hello", (<-next.Messages).Content)
}

func TestDel_Twice_NoPanic(t *testing.T) {
	m := manager.NewMessageQueueManager()
	sub := m.Add(1, "device-a")

	assert.NotPanics(t, func() {
		m.Del(sub)
		m.Del(sub)
	})
}

// --- Deliver ---

func TestDeliver_OnlyToGivenUsers(t *testing.T) {
	m := manager.NewMessageQueueManager()
	member := m.Add(1, "device-a")
	nonMember := m.Add(2, "device-b")

	delivered := m.Deliver([]int64{1}, domain.Message{Content: "hello"})

	assert.Equal(t, map[manager.DeviceKey]struct{}{
		{UserID: 1, DeviceID: "device-a"}: {},
	}, delivered)
	assert.Equal(t, "hello", (<-member.Messages).Content)
	assert.Empty(t, nonMember.Messages)
}

func TestDeliver_NoSubscribers_ReturnsEmpty(t *testing.T) {
	m := manager.NewMessageQueueManager()

	assert.Empty(t, m.Deliver([]int64{1, 2, 3}, domain.Message{}))
}

// 큐가 가득 찬 기기는 구독이 끊기고 반환 목록(=스트림 전달 성공)에서 빠진다.
func TestDeliver_FullQueueEvictsAndExcludes(t *testing.T) {
	m := manager.NewMessageQueueManager()
	slow := m.Add(1, "slow")
	fast := m.Add(1, "fast")

	for range queueSize {
		m.Deliver([]int64{1}, domain.Message{})
		<-fast.Messages
	}

	delivered := m.Deliver([]int64{1}, domain.Message{Content: "overflow"})

	assert.Equal(t, map[manager.DeviceKey]struct{}{
		{UserID: 1, DeviceID: "fast"}: {},
	}, delivered)
	requireClosed(t, slow.Messages)
	assert.Equal(t, "overflow", (<-fast.Messages).Content)

	// evict 이후에는 더 이상 전달 대상이 아니다.
	delivered = m.Deliver([]int64{1}, domain.Message{})
	assert.NotContains(t, delivered, manager.DeviceKey{UserID: 1, DeviceID: "slow"})
}

// --- CloseAll ---

func TestCloseAll_ClosesAllAndRejectsAdd(t *testing.T) {
	m := manager.NewMessageQueueManager()
	a := m.Add(1, "device-a")
	b := m.Add(2, "device-b")

	m.CloseAll()

	requireClosed(t, a.Messages)
	requireClosed(t, b.Messages)

	late := m.Add(3, "device-c")
	requireClosed(t, late.Messages)
	assert.Empty(t, m.Deliver([]int64{1, 2, 3}, domain.Message{}))

	// CloseAll 이후의 Del도 안전해야 한다.
	assert.NotPanics(t, func() { m.Del(a) })
}

// --- 동시성 (go test -race) ---

// --- Subscriptions ---

// 교체·해제 뒤에는 현재 살아 있는 구독만 남는다.
func TestSubscriptions_ReturnsCurrentSnapshot(t *testing.T) {
	m := manager.NewMessageQueueManager()

	old := m.Add(1, "phone")
	phone := m.Add(1, "phone")
	tablet := m.Add(1, "tablet")
	other := m.Add(2, "phone")
	m.Del(tablet)
	m.Del(old)

	assert.ElementsMatch(t, []domain.Subscription{
		{ID: phone.ID, UserID: 1, DeviceID: "phone"},
		{ID: other.ID, UserID: 2, DeviceID: "phone"},
	}, m.Subscriptions())
}

func TestSubscriptions_AfterCloseAll_Empty(t *testing.T) {
	m := manager.NewMessageQueueManager()
	m.Add(1, "phone")

	m.CloseAll()

	assert.Empty(t, m.Subscriptions())
}

func TestConcurrent_AddDelDeliver(t *testing.T) {
	m := manager.NewMessageQueueManager()

	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for range 50 {
				sub := m.Add(int64(i%5), "device")
				m.Del(sub)
			}
		}()
		go func() {
			defer wg.Done()
			for range 50 {
				m.Deliver([]int64{0, 1, 2, 3, 4}, domain.Message{})
				m.Subscriptions()
			}
		}()
	}
	wg.Wait()

	assert.NotPanics(t, m.CloseAll)
}
