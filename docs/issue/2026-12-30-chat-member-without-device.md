# 기기 행이 없는 채널 멤버가 실시간 메시지를 받지 못하는 문제

chat은 스트림 전달 대상을 api의 `GetChannelDevices` 결과에서 만든다.
`devices` 행이 없는 멤버는 `ReceiveMessage` 스트림을 열고 있어도 메시지를 받지 못한다.

| 항목 | 내용 |
| --- | --- |
| 발견 | 2026-12-30 (docs/backend 재구성 중 코드 읽기) |
| 상태 | 미해결 |
| 위치 | `backend/chat/internal/usecase/chat_usecase.go` (`deliver`), `backend/api/.../device/service/DeviceService.java` (`getDevicesByChannelId`), `auth/service/AuthService.java` (`upsertFcmToken`) |

## 1. 증상

스트림이 연결돼 있는데 다른 사람이 보낸 새 메시지, 수정, 삭제가 오지 않는다. FCM도 오지 않는다. 방에 다시 들어가 조회하면 보인다.

## 2. 원인

- `getDevicesByChannelId`는 채널 참여자의 `userId`로 `devices` 테이블을 조회해 행만 돌려준다. 행이 없는 참여자는 결과에 없다.
- `deliver`는 이 결과의 `userId`와 발신자만 `memberIDs`에 넣는다. 다른 멤버의 전달 큐가 있어도 넣지 않는다.
- `devices` 행은 `upsertFcmToken`에서만 생긴다. 빈 `fcm_token`은 validator가 거절한다.

## 3. 행이 없는 경우

- FCM 토큰을 한 번도 등록하지 못한 클라이언트. 앱은 Windows에서 토큰을 등록하지 않는다. 토큰 발급이나 등록 호출이 실패한 경우도 같다.
- 한 기기에서 다른 계정으로 로그인한 경우. `upsertFcmToken`은 같은 `deviceId` 행이 있으면 토큰만 바꾸고 `user_id`는 그대로 둔다. 앱의 `deviceId`는 로그아웃해도 유지된다. 이 기기만 쓰는 두 번째 계정은 행이 없다. 이 문제는 [api/overview.md](../backend/api/overview.md#devices)에도 있다.

## 4. 함께 확인한 것

- `channel:{id}:all_users` 캐시는 TTL이 10분이다. 기기를 새로 등록해도 반영이 늦을 수 있다.
- 앱의 `NotificationService.retryTokenUpload`는 `_fcmToken`에 값을 넣는 코드가 없어 아무것도 하지 않는다(`mobile/lib/core/services/notification_service.dart`).

## 5. 재현

실행하지 않음, 코드로 추론.

1. 유저 A와 B가 있는 채널을 만든다. B는 `UpsertFcmToken`을 부르지 않는다.
2. B가 `ReceiveMessage`를 구독한다.
3. A가 `SendMessage`를 부른다. B의 스트림에는 아무것도 오지 않는다.

## 6. 해결 방향 (제안)

전달 대상(채널 멤버)과 푸시 대상(기기)을 분리한다. `proto`가 바뀌므로 [`docs/backend/architect/`](../backend/architect/README.md)에서 먼저 제안한다.

1. api가 채널 멤버 `userId` 목록을 함께 주거나 별도 RPC로 준다. chat은 이 목록으로 스트림에 전달하고, 기기 목록은 FCM에만 쓴다.
2. 계정을 바꿔 로그인하면 `devices.user_id`도 바꾼다. 이것만으로는 토큰을 등록하지 못한 클라이언트가 남는다.
3. 회귀 테스트를 추가한다. 기기가 없는 멤버의 구독에도 메시지가 들어와야 한다.

## 7. 함께 볼 문서

- [api-chat.md](../backend/architect/api-chat.md#api의-getchanneldevices가-보장하는-것)
- [push-delivery.md](../backend/chat/push-delivery.md)
