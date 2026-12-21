# architect

시스템 전체 설계와 frontend ↔ backend 계약을 다룬다.

## 여기에 두는 것

- 시스템 전체 구조 (구성 요소, 배포 구성, 데이터 흐름)
- frontend와 backend 사이의 계약
  - 클라이언트 공개 API (`proto/` 정의의 의미, 버전 정책, 호환성 규칙)
  - 인증·세션 흐름
  - 채팅, 시그널링 등 클라이언트가 따라야 하는 프로토콜 흐름
- 양쪽에 영향을 주는 설계 결정과 그 이유

## 여기에 두지 않는 것

- 백엔드 내부에서만 쓰는 설계 → [`backend/architect/`](../backend/architect/)
- 프론트엔드 내부에서만 쓰는 설계 → [`frontend/architect/`](../frontend/architect/)
