# frontend/architect

프론트엔드 전체 설계와 mobile, desktop 앱의 계약·설계를 다룬다.

## 여기에 두는 것

- 프론트엔드 전체 구조 (공유 모듈, 상태 관리, 네트워크 계층)
- 앱 간 계약
  - mobile과 desktop이 공유하는 코드·모듈의 인터페이스
  - 공통 동작 규칙 (인증 상태, 알림, 오프라인 처리 등)
- mobile, desktop 각 앱의 설계와 그 이유

## 여기에 두지 않는 것

- 백엔드와의 계약 → [`docs/architect/`](../../architect/)
- 앱 하나의 빌드·구현 메모 → 해당 앱 디렉터리 ([`mobile/`](../mobile/), [`desktop/`](../desktop/))
