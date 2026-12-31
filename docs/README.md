# docs

danmalgi 프로젝트 문서.

| 디렉터리 | 내용 |
| --- | --- |
| [`architect/`](architect/) | 전체 시스템 설계, frontend ↔ backend 계약 |
| [`backend/`](backend/) | 백엔드 설계와 서버별 문서 |
| [`frontend/`](frontend/) | 프론트엔드 설계와 앱별 문서 |
| [`issue/`](issue/) | 이슈 기록 (문제 상황, 원인, 해결 과정) |
| [`roadmap/`](roadmap/) | 버전별 목표 기능과 쪽별 진행 상황 |
| [`git-flow.md`](git-flow.md) | 브랜치 운영 규칙 |

frontend와 backend는 [`architect/`](architect/)의 계약을 통해 협업한다.

설계와 계약은 범위에 맞는 `architect/`에 둔다.

- frontend와 backend가 함께 지켜야 하는 것 → `docs/architect/`
- 백엔드 서버(api, chat, signaling) 사이의 것 → `docs/backend/architect/`
- 프론트엔드 앱(mobile, desktop)에 걸친 동작은 backend를 거치므로 `docs/architect/`에 둔다. 두 앱이 함께 쓰는 디자인은 `docs/frontend/design/`에 둔다.
