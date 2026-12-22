# architect

시스템 전체 설계와 frontend ↔ backend 계약을 다룬다.

## 협업 방식

frontend와 backend는 이 디렉터리의 계약을 통해 협업한다.

- 계약이 양쪽 구현의 기준이다. 계약에 적히지 않은 동작에 기대지 않는다.
- 상대에게 필요한 변경은 계약 문서를 고치는 것으로 시작한다. 계약이 합의된 뒤 각자 구현한다.
- 구현이 계약과 다르면 구현을 고치거나, 계약 변경을 다시 합의한다.

## 여기에 두는 것

- 시스템 전체 구조 (구성 요소, 배포 구성, 데이터 흐름)
- frontend와 backend 사이의 계약
  - 클라이언트 공개 API (`proto/` 정의의 의미, 버전 정책, 호환성 규칙)
  - 인증·세션 흐름
  - 채팅, 시그널링 등 클라이언트가 따라야 하는 프로토콜 흐름
- 양쪽에 영향을 주는 설계 결정과 그 이유

## 문서

| 문서 | 내용 |
| --- | --- |
| [chat-message-delivery.md](chat-message-delivery.md) | 앱이 chat `ReceiveMessage` 스트림을 여닫는 규칙, 이벤트·FCM 처리 |

## 여기에 두지 않는 것

- 백엔드 내부에서만 쓰는 설계 → [`backend/architect/`](../backend/architect/)
- 프론트엔드 내부에서만 쓰는 설계 → [`frontend/architect/`](../frontend/architect/)
