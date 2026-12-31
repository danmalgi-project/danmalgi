# 푸시 알림

앱이 메시지를 받을 수 없을 때 새 메시지를 알림으로 알린다.

| 항목 | 내용 |
| --- | --- |
| 버전 | [MVP](README.md) |
| 공개 API | `auth.v1` (`UpsertFcmToken`) |
| 설계 문서 | [chat-message-delivery.md](../../architect/chat-message-delivery.md) |

상태는 [버전 README](README.md)의 진행 표에 있다. 이 문서에는 범위와 작업만 적는다.

## 범위

이 버전에 들어가는 것:

- 기기 FCM 토큰 등록
- 수신 스트림이 없는 기기에 새 메시지 FCM 발송

이 버전에 들어가지 않는 것:

- 없음

## backend

- [x] `UpsertFcmToken` 구현 (api)
- [x] FCM 발송 구현 (chat)
- [ ] 발송 조건을 정한 [chat-message-delivery.md](../../architect/chat-message-delivery.md) 수락

## mobile

- [ ] 채팅의 스트림 전환에 맞춰 FCM 처리 규칙 맞추기 — [chat.md](chat.md#mobile)

## desktop

- [ ] 데스크톱 알림 방식 정하기 (FCM 사용 여부)

## design

- design 담당이 적는다.
