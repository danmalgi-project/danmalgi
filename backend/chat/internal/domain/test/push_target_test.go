package test

import (
	"testing"

	"github.com/danmalgi-project/danmalgi-chat-server/internal/domain"
	"github.com/stretchr/testify/assert"
)

func pushDevice(userID int64, deviceID string) *domain.Device {
	return &domain.Device{UserId: userID, DeviceId: deviceID}
}

func streamed(userIDs ...int64) map[int64]struct{} {
	m := make(map[int64]struct{}, len(userIDs))
	for _, id := range userIDs {
		m[id] = struct{}{}
	}
	return m
}

// 스트림으로 받은 기기가 하나라도 있는 유저는 모든 기기가 FCM 대상에서 빠진다.
func TestPushTargets_StreamedUser_ExcludesAllDevices(t *testing.T) {
	devices := []*domain.Device{pushDevice(2, "phone"), pushDevice(2, "tablet")}

	targets := domain.PushTargets(devices, streamed(2))

	assert.Empty(t, targets)
}

// 스트림으로 하나도 받지 못한 유저는 모든 기기가 같은 순서로 FCM 대상이다.
func TestPushTargets_UnstreamedUser_IncludesAllDevices(t *testing.T) {
	devices := []*domain.Device{pushDevice(2, "phone"), pushDevice(2, "tablet")}

	targets := domain.PushTargets(devices, streamed())

	assert.Equal(t, devices, targets)
}

// 접속 유저와 미접속 유저가 섞이면 미접속 유저의 기기만 남는다.
func TestPushTargets_MixedUsers_OnlyUnstreamedUsersDevices(t *testing.T) {
	aPhone, aTablet := pushDevice(2, "phone"), pushDevice(2, "tablet")
	bPhone, bTablet := pushDevice(3, "phone"), pushDevice(3, "tablet")

	targets := domain.PushTargets([]*domain.Device{aPhone, bPhone, aTablet, bTablet}, streamed(2))

	assert.Equal(t, []*domain.Device{bPhone, bTablet}, targets)
}

// 기기 목록에 없는 유저가 스트림으로 받았어도 다른 유저 판정에는 영향이 없다.
func TestPushTargets_StreamedUserWithoutRegisteredDevice_NoEffect(t *testing.T) {
	devices := []*domain.Device{pushDevice(2, "phone")}

	targets := domain.PushTargets(devices, streamed(99))

	assert.Equal(t, devices, targets)
}

func TestPushTargets_EmptyDevices_ReturnsEmpty(t *testing.T) {
	assert.Empty(t, domain.PushTargets(nil, streamed(2)))
	assert.Empty(t, domain.PushTargets([]*domain.Device{}, streamed()))
}
