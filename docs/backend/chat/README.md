# backend/chat 문서

채팅 서버 문서. 코드는 [`backend/chat/`](../../../backend/chat/)에 있고, 문서 안의 코드 경로(`internal/...`, `pkg/...`)는 그 디렉터리 기준이다.
서버 간 계약은 [`docs/backend/architect/`](../architect/), 클라이언트와의 계약은 [`docs/architect/`](../../architect/)에 둔다.

**코드를 읽어서는 알 수 없는 것**만 적는다 — 왜 그렇게 되어 있는지, 바꾸면 무엇이 깨지는지, 아직 없는 것이 무엇인지.
API 시그니처나 메서드 목록은 여기 없다. proto(`proto/danmalgi`, `backend/proto/danmalgi`)와 코드를 본다.

---

## 1. 문서 목록

### 01-foundation — 이 시스템이 무엇인가

| 문서 | 답하는 질문 |
|---|---|
| [system-overview.md](01-foundation/system-overview.md) | 이 서버는 무엇을 소유하고 무엇을 남에게 맡기나 |
| [domain-glossary.md](01-foundation/domain-glossary.md) | 채널·디바이스·온라인·key 는 여기서 무슨 뜻인가 |
| [data-model.md](01-foundation/data-model.md) | 어떤 데이터가 어디에 어떤 모양으로 있나 |

### 02-domain — 비즈니스 규칙

| 문서 | 답하는 질문 |
|---|---|
| [message-lifecycle.md](02-domain/message-lifecycle.md) | 메시지가 생기고 고쳐지고 지워질 때 무슨 일이 일어나나 |
| [presence-and-streaming.md](02-domain/presence-and-streaming.md) | "지금 보고 있다" 를 어떻게 알고, 메시지를 어떻게 밀어주나 |

### 03-integration — 바깥과 맞닿는 경계

| 문서 | 답하는 질문 |
|---|---|
| [backend-contract.md](03-integration/backend-contract.md) | backend 와 주고받는 것, 서로 무엇에 기대고 있나 |
| [push-delivery.md](03-integration/push-delivery.md) | 누구에게 푸시가 가고 누구에게 안 가나 |
| [file-storage.md](03-integration/file-storage.md) | 첨부가 어떻게 올라가고 어떻게 내려가나 |
| [client-stream-guide.md](03-integration/client-stream-guide.md) | 클라이언트는 스트림을 언제 열고 닫고, 이벤트와 FCM 을 어떻게 처리하나 |

### 04-conventions — 코드를 쓸 때 지키는 것

| 문서 | 답하는 질문 |
|---|---|
| [code-conventions.md](04-conventions/code-conventions.md) | 이 리포에서 Go 코드를 어떤 모양으로 쓰나 |
| [proto-workflow.md](04-conventions/proto-workflow.md) | proto 와 생성물을 어떻게 다루나 |
| [doc-conventions.md](04-conventions/doc-conventions.md) | 이 문서들을 어떤 기준으로 쓰나 |

### issue — 큰 이슈의 원인과 해결 기록

| 문서 | 답하는 질문 |
|---|---|
| [2026-10-14-receive-message-presence-race.md](../../issue/2026-10-14-receive-message-presence-race.md) | 앱을 보고 있는데 푸시가 가거나 메시지가 아무 데도 안 가던 레이스는 왜 생겼고 어떻게 막았나 |

---

## 2. 빠른 참조

| 알고 싶은 것 | 어디 |
|---|---|
| 메시지 정렬·페이지네이션이 왜 snowflake 에 묶여 있나 | [message-lifecycle.md #2](02-domain/message-lifecycle.md#2-id-가-곧-순서다) |
| 첨부 URL 을 왜 저장하지 않나 | [file-storage.md #2](03-integration/file-storage.md#2-key-만-저장하고-볼-때마다-발급한다) |
| 온라인 판정을 왜 Redis 가 아니라 전달 큐로 하나 | [presence-and-streaming.md #2](02-domain/presence-and-streaming.md#2-온라인-은-전달-큐에-있느냐다) |
| Redis presence 는 무엇을 판정하나 (다른 인스턴스 접속분만) | [presence-and-streaming.md #2](02-domain/presence-and-streaming.md#다른-인스턴스는-redis-presence-로-본다) |
| 푸시가 안 가는 경우 | [push-delivery.md #3](03-integration/push-delivery.md#3-누구에게-가지-않나) |
| backend 호출에 토큰이 실리나 | [backend-contract.md #4](03-integration/backend-contract.md#4-토큰-전파) |
| 서버를 여러 대로 못 늘리는 이유 | [presence-and-streaming.md #7](02-domain/presence-and-streaming.md#7-단일-인스턴스-전제) |
| 수정·삭제 권한은 누가 보나 | [message-lifecycle.md #4](02-domain/message-lifecycle.md#4-작성자-검증이-없다) |
| proto 를 바꿔야 할 때 | [proto-workflow.md](04-conventions/proto-workflow.md) |

---

## 3. 디렉터리 기준

| 디렉터리 | 넣는 것 | 바뀌는 빈도 |
|---|---|---|
| `01-foundation` | 용어, 구성, 데이터 — 이 서비스가 다루는 대상 자체 | 낮다 |
| `02-domain` | 상태 전이, 불변식 — "이럴 땐 이렇게 동작한다" | 중간 |
| `03-integration` | 다른 서버·외부 시스템과의 계약 | 중간 |
| `04-conventions` | 코드·문서를 쓸 때 지키는 작업 규약 | 코드와 같이 |

새 문서의 위치는 [doc-conventions.md 의 판단 흐름](04-conventions/doc-conventions.md#새-문서를-어디에-넣나) 을 따른다.
02-domain 은 패키지가 아니라 **상태를 가진 개념** 단위로 한 편씩 쓴다.

---

## 4. 알려진 빈틈 모음

운영 전에 판단해야 할 것들. 각 문서의 ⚠ 를 여기 모은다.

| 항목 | 현재 상태 | 문서 |
|---|---|---|
| 메시지 수정·삭제 권한 | **서버가 검증하지 않는다** — 토큰만 있으면 남의 메시지를 고칠 수 있다 | [message-lifecycle.md](02-domain/message-lifecycle.md#4-작성자-검증이-없다) |
| 저장 후 실패 | **롤백 없음** — 브로드캐스트·푸시가 실패해도 메시지는 남는다 | [message-lifecycle.md](02-domain/message-lifecycle.md#5-실패는-되돌리지-않는다) |
| 푸시 실패 | **무시된다** — 고루틴으로 띄우고 반환값을 버린다 | [push-delivery.md](03-integration/push-delivery.md#5-알려진-빈틈) |
| 무효 FCM 토큰 | **정리하지 않는다** — 로그만 남는다 | [push-delivery.md](03-integration/push-delivery.md#5-알려진-빈틈) |
| 다중 인스턴스 | **불가** — 메시지가 인스턴스 간에 넘어가지 않아 다른 인스턴스 접속 유저는 스트림도 푸시도 못 받고, snowflake 노드 번호가 고정이다 | [presence-and-streaming.md](02-domain/presence-and-streaming.md#7-단일-인스턴스-전제) |
| 비정상 종료 후 presence | **최대 60초 유실** — Redis 표식이 TTL 동안 남아 다른 인스턴스가 FCM 을 보내지 않는다 | [presence-and-streaming.md](02-domain/presence-and-streaming.md#8-알려진-빈틈) |
| 끊긴 연결 감지 | **최대 약 90초** — gRPC keepalive 로만 감지한다. 그동안 큐에만 쌓이고 FCM 이 가지 않는다 | [presence-and-streaming.md](02-domain/presence-and-streaming.md#5-끊김-감지는-keepalive-에-맡긴다) |
| 멤버십 캐시가 스트림 대상도 정한다 | **최대 10분 지연** — `all_users` 캐시가 늦게 반영되면 새 채널 메시지가 늦게 오거나 나간 채널 메시지가 계속 온다. backend 가 멤버 변경 시 키를 지우는 것으로 해소 예정 | [backend-contract.md](03-integration/backend-contract.md#멤버십-변경-시-캐시-삭제-backend-담당-적용-예정) |
| backend 호출 토큰 전파 | **꺼져 있다** — 인터셉터가 주석 처리돼 있어 backend 호출에 토큰이 실리지 않는다 | [backend-contract.md](03-integration/backend-contract.md#4-토큰-전파) |
| 도메인 에러 코드 | **전달되지 않는다** — 매핑 미들웨어가 주석 처리돼 있다 | [backend-contract.md](03-integration/backend-contract.md#6-알려진-빈틈) |
| 첨부 업로드 경로 | **gRPC 메시지에 통째로 싣는다** — 크기 제한이 파일 정책과 어긋난다 | [file-storage.md](03-integration/file-storage.md#4-업로드-경로의-한계) |
| 첨부 삭제 | **없다** — 메시지를 지워도 객체가 남는다 | [file-storage.md](03-integration/file-storage.md#5-알려진-빈틈) |
| 채널 미리보기 응답 | **누락과 빈 채널을 구분할 수 없다** | [backend-contract.md](03-integration/backend-contract.md#5-채널-미리보기-계약) |
| 서비스 JWT 계약 | **미확정** — claim 이름·스킴이 backend 와 합의되지 않았다 | [backend-contract.md](03-integration/backend-contract.md#3-인증-경계) |
| 스키마 마이그레이션 | **없다** — `erd.cql` 을 사람이 적용한다 | [data-model.md](01-foundation/data-model.md#5-알려진-빈틈) |
| 문서-코드 동기화 검사 | **없다** — `check-test-sync.sh` 는 테스트만 본다 | [doc-conventions.md](04-conventions/doc-conventions.md#9-알려진-빈틈) |

---

## 5. 이 문서들을 고치는 기준

- **동작을 바꾸는 PR 은 문서도 같은 PR 에서 고친다.** 나중에 몰아서 고치면 어긋난 채로 남는다.
- **코드를 열면 보이는 것은 쓰지 않는다.** 메서드 목록·필드 나열·줄 번호는 넣지 않는다.
- **"왜" 를 쓴다.** 무엇을 하는지가 아니라 왜 그렇게 했고 바꾸면 무엇이 깨지는지를 적는다.
- **⚠ 를 새로 붙이면 위 [빈틈 모음](#4-알려진-빈틈-모음) 에 한 줄 추가**하고, 고쳐지면 같이 지운다.
- 문서 한 편의 골격·표현 도구·문체는 [doc-conventions.md](04-conventions/doc-conventions.md) 에 있다.

---

## 6. 다른 곳에 있는 문서

| 무엇 | 어디 |
|---|---|
| 레이어 규약, 테스트·mock 위치, 빌드·검증 명령 | [`backend/chat/CLAUDE.md`](../../../backend/chat/CLAUDE.md) |
| 실행 방법, 패키지 개요, Docker | [`backend/chat/README.md`](../../../backend/chat/README.md) |
| 환경 변수 | `backend/chat/.env.example` |
| proto 정본 | 저장소 루트의 `proto/danmalgi`, `backend/proto/danmalgi` |
| api(Java) 내부 동작 | [`docs/backend/api/`](../api/README.md) |
