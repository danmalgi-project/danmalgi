# backend/architect

백엔드 전체 설계와 api, chat, signaling 서버의 계약·설계를 다룬다.

## 여기에 두는 것

- 백엔드 전체 구조 (서버 구성, 저장소, 메시지 브로커, 배포)
- 서버 간 계약
  - 내부(private) API (`backend/proto/` 정의의 의미, 버전 정책)
  - 서버 간 이벤트와 메시지 흐름
- api, chat, signaling 각 서버의 설계와 그 이유
- 여러 서버에 걸친 공통 규칙 (에러 처리, 로깅, 인증 전파 등)

## 여기에 두지 않는 것

- 클라이언트와의 계약 → [`docs/architect/`](../../architect/)
- 서버 하나의 운영·구현 메모 → 해당 서버 디렉터리 ([`api/`](../api/), [`chat/`](../chat/), [`signaling/`](../signaling/))
