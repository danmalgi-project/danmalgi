# 채팅

채널에서 메시지를 주고받고, 읽음 상태를 맞춘다.

| 항목 | 내용 |
| --- | --- |
| 버전 | [MVP](README.md) |
| 공개 API | `chat.v1` |
| 설계 문서 | [chat-message-delivery.md](../../architect/chat-message-delivery.md) |

상태는 [버전 README](README.md)의 진행 표에 있다. 이 문서에는 범위와 작업만 적는다.

## 범위

이 버전에 들어가는 것:

- 메시지 보내기, 앱 전체 상시 수신 스트림
- 메시지 수정·삭제
- 이전 메시지 조회
- 읽음 표시와 안 읽은 수

이 버전에 들어가지 않는 것:

- 없음

## backend

- [x] `chat.v1` 구현 (chat). 수신 경로는 설계 문서대로 구현됨
- [ ] [chat-message-delivery.md](../../architect/chat-message-delivery.md) 수락 (mobile·desktop 확인 대기)

## mobile

`features/chat`에 구현돼 있다.

- [ ] [chat-message-delivery.md](../../architect/chat-message-delivery.md) 확인
- [ ] `ReceiveMessage`를 채팅방마다 열던 방식에서 앱 전체 상시 스트림 하나로 전환 — [이슈](../../issue/2026-10-14-receive-message-presence-race.md)

## desktop

- [ ] [chat-message-delivery.md](../../architect/chat-message-delivery.md) 확인
- 구현 작업은 앱 이전 뒤에 적는다.

## design

- design 담당이 적는다.
