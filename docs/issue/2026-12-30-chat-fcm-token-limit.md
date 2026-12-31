# FCM 대상 토큰이 500개를 넘으면 푸시가 모두 실패하는 문제

chat은 FCM 토큰을 나누지 않고 `SendEachForMulticast`를 한 번 부른다.
토큰이 500개를 넘으면 그 메시지의 푸시는 하나도 나가지 않는다.

| 항목 | 내용 |
| --- | --- |
| 발견 | 2026-12-30 (docs/backend 재구성 중 코드 읽기) |
| 상태 | 미해결 |
| 위치 | `backend/chat/internal/usecase/push_usecase.go` (`SendPushMessage`), `internal/usecase/chat_usecase.go` (`SendMessage`) |

## 1. 증상

오프라인 대상 기기가 500개를 넘는 채널에서 아무도 푸시를 받지 못한다. 로그도 남지 않는다.

## 2. 원인

- `SendPushMessage`는 모든 토큰을 `MulticastMessage` 하나에 담는다.
- Firebase Admin SDK `firebase.google.com/go/v4` v4.18.0은 토큰이 500개를 넘으면 보내기 전에 에러를 돌려준다(`messaging/messaging_batch.go`의 `maxMessages`). 라이브러리 소스를 읽어 확인했다.
- `SendMessage`는 `go c.pushUsecase.SendPushMessage(...)`로 부르고 반환값을 버린다.

## 3. 영향

- 해당 메시지의 FCM이 전부 빠진다. 메시지는 저장되므로 앱을 열면 보인다.
- 기준은 유저 수가 아니라 토큰 수다. 기기를 여러 개 쓰면 더 빨리 닿는다.
- chat은 죽은 토큰을 정리하지 않는다. 시간이 지나면 토큰 수가 늘어난다.
- 지금 운영에 이 크기의 채널이 있는지는 확인하지 않았다.

## 4. 재현

실행하지 않음, 코드로 추론. 토큰이 있는 기기 501개를 대상으로 `SendPushMessage`를 부른다. `FcmSender`를 가짜로 바꾸면 SDK의 검사를 거치지 않으므로, 테스트는 호출당 토큰 수를 확인해야 한다.

## 5. 해결 방향 (제안)

1. 토큰을 500개씩 나눠 보낸다. 한 묶음이 실패해도 나머지는 보낸다.
2. `SendPushMessage`의 에러를 로그로 남긴다.
3. 회귀 테스트를 추가한다. 501개면 두 번 부르고, 각 호출은 500개 이하여야 한다.

## 6. 함께 볼 문서

- [push-delivery.md](../backend/chat/push-delivery.md#5-발송은-best-effort다)
