package domain

// PushTargets는 FCM 대상 기기를 고른다.
//
// 도메인 규칙: 유저의 기기 중 하나라도 접속 중이면(이 인스턴스에서 스트림으로 받았거나 다른 인스턴스에 접속해 있으면)
// 그 유저의 어떤 기기에도 FCM을 보내지 않는다. 접속 중인 기기가 하나도 없는 유저의 기기만 대상이다.
// devices 순서를 유지한다.
func PushTargets(devices []*Device, onlineUserIDs map[int64]struct{}) []*Device {
	targets := make([]*Device, 0, len(devices))
	for _, d := range devices {
		if _, ok := onlineUserIDs[d.UserId]; ok {
			continue
		}
		targets = append(targets, d)
	}

	return targets
}
