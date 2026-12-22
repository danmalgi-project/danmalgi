# 시스템 개요

이 서버는 **채널 안에서 일어나는 일만 소유한다.** 유저도, 채널 멤버십도, 채널 이름도 backend 것이다.
그래서 거의 모든 기능이 "내가 가진 것 + backend 에서 받아온 것" 의 조합으로 만들어진다.

---

## 1. 큰 그림

```mermaid
flowchart LR
    App["앱"]
    Chat["chat-server<br/>(이 리포)"]
    Backend["backend<br/>(Java API 서버)"]
    Cassandra[("Cassandra<br/>메시지")]
    Redis[("Redis<br/>접속 상태 · 캐시")]
    R2[("R2<br/>첨부")]
    FCM["FCM"]

    App -- "chat.v1.ChatService" --> Chat
    App -- "그 밖의 모든 API" --> Backend
    Backend -- "chat_store.v1<br/>(마지막 메시지)" --> Chat
    Chat -- "user_store · device_store · dm_store" --> Backend
    Chat --> Cassandra
    Chat --> Redis
    Chat --> R2
    Chat -- "오프라인 대상" --> FCM
```

앱은 **두 서버에 따로 붙는다.** 채팅만 이쪽이고 나머지는 backend 다.
그래서 이 서버에는 로그인도, 친구 목록도, 채널 생성도 없다.

---

## 2. 무엇을 소유하나

| 소유한다 | 그래서 여기서 결정한다 |
|---|---|
| 채널 안의 메시지 본문과 첨부 | 저장 형태, 정렬, 페이지네이션 ([message-lifecycle.md](../02-domain/message-lifecycle.md)) |
| "지금 이 기기가 연결돼 있는가" | 온라인 판정 기준과 전달 큐 ([presence-and-streaming.md](../02-domain/presence-and-streaming.md)) |
| 실시간 전달 | 누구에게 언제 밀어주나 |
| 오프라인 푸시 발송 | 누가 대상인가 ([push-delivery.md](../03-integration/push-delivery.md)) |

| 소유하지 않는다 | 어디서 받나 |
|---|---|
| 유저 프로필 | `user_store.v1` + Redis 캐시 |
| 채널 멤버십·디바이스·FCM 토큰 | `device_store.v1` |
| 채널 이름 | `dm_store.v1` (배선만 있고 호출부가 없다) |
| 채널 생성·권한·차단 | 아예 없다. 채널은 `channel_id` 로 주어질 뿐이다 |

### 왜 이렇게 갈랐나

채팅은 **쓰기가 많고 지연에 민감한** 작업이라 Cassandra + 스트리밍으로 따로 빼고, 나머지 관계형
데이터는 backend 의 RDB 에 남겼다. 대신 **이 서버는 권한 판단의 근거를 갖지 못한다** —
"이 유저가 이 채널에 속하는가" 를 스스로 알 수 없어서, 채널 멤버십이 필요한 판단은 전부
`device_store` 응답에 의존한다.

---

## 3. 요청이 지나가는 길

```mermaid
flowchart TB
    In["gRPC 요청"] --> Auth["인증 인터셉터<br/>사용자 JWT / 서비스 JWT 분기"]
    Auth --> H["handler<br/>입출력 변환만"]
    H --> U["usecase<br/>규칙이 전부 여기 있다"]
    U --> R["repository → Cassandra / R2"]
    U --> M["전달 큐 → 접속 중인 디바이스"]
    U --> Red["Redis — 접속 상태 · 캐시"]
    U --> C["client → backend"]
```

- **인증이 먼저다.** 핸들러는 사용자 정보가 이미 컨텍스트에 있다고 가정하고 error 를 보지 않는다.
  근거는 [backend-contract.md #3](../03-integration/backend-contract.md#3-인증-경계) 에 있다.
- **핸들러에는 판단이 없다.** 검증 레이어가 따로 없어서, 입력 검증도 usecase 나 그 아래에서 일어난다.
- 레이어 규약 자체는 [CLAUDE.md](../../../../backend/chat/CLAUDE.md) 와 [code-conventions.md](../04-conventions/code-conventions.md) 에 있다.

---

## 4. 등록하는 서비스는 둘뿐이다

```go
// cmd/chat/main.go — registerGrpcService
chatv1.RegisterChatServiceServer(server, chatHandler)
chat_storev1.RegisterChatStoreServiceServer(server, chatStoreHandler)
```

공개 proto(`proto/danmalgi`)에는 auth, user, dm, friend, relationship, signaling 도 들어 있지만 **이 서버는 구현하지 않는다.**
공개 proto 전체를 생성하기 때문에 파일만 같이 딸려올 뿐이다. 그래서 리플렉션으로 서버를 훑으면
"proto 에만 있고 서버에 없는" 서비스가 잔뜩 나온다 — 정상이다.

---

## 5. 알려진 빈틈

| 항목 | 현재 상태 |
|---|---|
| 채널 멤버십 확인 | **없다** — 채널 ID 만 알면 남의 채널 메시지도 읽고 쓸 수 있다. 권한은 backend 와 클라이언트에 맡겨져 있다 |
| 단일 인스턴스 전제 | **깨진다** — 접속 여부는 Redis presence 로 공유하지만 메시지는 인스턴스 간에 넘어가지 않는다. 다른 인스턴스에 붙은 유저는 스트림도 푸시도 받지 못한다 ([presence-and-streaming.md](../02-domain/presence-and-streaming.md#7-단일-인스턴스-전제)) |
| `dm_store` 연동 | **미완** — 클라이언트만 배선돼 있고 호출부가 없다 |

---

## 6. 함께 볼 문서

- [domain-glossary.md](domain-glossary.md) — 여기 나온 용어들의 정확한 뜻
- [data-model.md](data-model.md) — 소유한 데이터가 실제로 어디에 어떤 모양으로 있나
- [backend-contract.md](../03-integration/backend-contract.md) — backend 와의 경계에서 무엇이 오가나
