# backend/architect

백엔드 전체 설계와 api, chat, signaling 서버의 계약·설계를 다룬다.

## 협업 방식

서버 사이에 걸친 설계는 **api, chat, signaling 세 모듈 사이의 계약**으로 진행한다.
절차와 상태(`제안` → `수락` → `완료`, 또는 `반려`)는 [`docs/architect/`](../../architect/README.md#협업-방식)와 같다.
새 문서는 [`template/design.md`](template/design.md)로 쓴다.

다른 점은 확인 단위다.

- **확인은 모듈 단위로 한다.** 각 모듈 입장에서 자기 구현에 문제가 없는지 보고, 문서의 확인 표에 모듈별로 표시한다.
  설계가 닿지 않는 모듈도 "해당 없음"으로 남긴다.
- 지금은 세 모듈 담당이 한 사람(`README.md` "담당" 표의 backend 담당)이라 PR 승인으로 수락을 표시할 수 없다.
  그래서 **확인 표의 세 모듈이 모두 채워지면 수락**으로 보고, 상태를 `수락`으로 바꿔 병합한다.
  모듈 담당이 나뉘면 `docs/architect/`처럼 각 담당의 PR 승인으로 바꾼다.
- 클라이언트에도 영향이 가는 설계는 `docs/architect/`에 따로 제안하고, 그쪽이 수락된 뒤에 서버 간 설계를 수락한다.

## 여기에 두는 것

- 백엔드 전체 구조 (서버 구성, 저장소, 메시지 브로커, 배포)
- 서버 간 계약
  - 내부(private) API (`backend/proto/` 정의의 의미, 버전 정책)
  - 서버 간 이벤트와 메시지 흐름
- 여러 서버에 걸친 공통 규칙 (에러 처리, 로깅, 인증 전파 등)

## 문서

| 문서 | 상태 | 내용 |
| --- | --- | --- |
| [overview.md](overview.md) | 설명 | 서버 3개의 책임, 호출 방향, 진실의 원천, 공유 Redis 키 (설계 제안이 아니라 지금 구조를 설명하는 문서라 상태를 두지 않는다) |
| [grpc-contract.md](grpc-contract.md) | 완료 | proto external/internal 분리, 소유권, 인증 라우팅, 버저닝 |
| [api-chat.md](api-chat.md) | 완료 | api ↔ chat 계약 — 유저·디바이스 조회, 채널 미리보기, 안 읽은 수, 인증 방향 |
| [api-signaling.md](api-signaling.md) | 완료 | api ↔ signaling 계약 — JWT 공유, `GetUsers` 응답 형태, 채널 id |
| [proto-workflow.md](proto-workflow.md) | 규약 | proto를 바꾸고 생성물을 갱신하는 절차 (설계가 아니라 작업 규약이라 상태를 두지 않는다) |

`완료` 세 문서는 이 절차 이전에 이미 구현된 동작을 정리한 것이다. 문서의 ⚠ 빈틈을 고치는 변경은 새 `제안`으로 진행한다.
새 문서를 추가하거나 상태가 바뀌면 이 표도 같이 고친다.

## 여기에 두지 않는 것

- 클라이언트와의 계약 → [`docs/architect/`](../../architect/README.md)
- 서버 하나의 설계와 구현 메모 → 해당 서버 디렉터리 ([`api/`](../api/README.md), [`chat/`](../chat/README.md), [`signaling/`](../signaling/README.md))
