# chat 개요

chat은 **채널 안에서 일어나는 일만 소유한다.** 유저, 채널 멤버십, 채널 이름은 api의 것이다. 그래서 거의 모든 기능이 "chat이 가진 것 + api에서 받아온 것"의 조합이다.

---

## 1. 무엇을 소유하고 무엇을 맡기나

서버 3개의 구성은 [architect/overview.md](../architect/overview.md)에 있다. chat에서 본 경계는 이렇다.

```mermaid
flowchart LR
    App["앱"] -- "chat.v1.ChatService" --> Chat["chat"]
    API["api"] -- "chat_store<br/>(마지막 메시지 · 안 읽은 수)" --> Chat
    Chat -- "user_store · device_store" --> API
    Chat --> Cassandra[("Cassandra")]
    Chat --> Redis[("Redis")]
    Chat --> R2[("R2")]
    Chat -- "오프라인 대상" --> FCM["FCM"]
```

| chat이 소유한다 | 규칙 |
| --- | --- |
| 메시지 본문과 첨부 | [message-lifecycle.md](message-lifecycle.md), [file-storage.md](file-storage.md) |
| 읽은 위치 | [5절](#읽은-위치--channel_read_cursors) |
| 기기의 접속 여부와 실시간 전달 | [presence-and-streaming.md](presence-and-streaming.md) |
| 오프라인 푸시 발송 | [push-delivery.md](push-delivery.md) |

| chat이 소유하지 않는다 | 어디서 받나 |
| --- | --- |
| 유저 프로필 | Redis `user:{id}`, 없으면 `user_store.v1` |
| 채널 멤버십, 기기, FCM 토큰 | `device_store.v1` |
| 채널 이름 | `dm_store.v1`. 클라이언트만 만들어 두었고 부르는 곳이 없다 |
| 채널 생성, 권한, 차단 | 없다. 채널은 `channel_id`로 주어질 뿐이다 |

chat을 api에서 뗀 이유는 [architect/overview.md](../architect/overview.md)에 있다. 그래서 **chat은 채널 멤버를 `device_store` 응답으로만 안다.** 그 응답은 전달 대상을 고르는 데만 쓴다.

> ⚠ 채널 멤버십을 확인하지 않는다. 채널 ID만 알면 남의 채널 메시지를 읽고 쓸 수 있다. 권한은 api와 클라이언트에 맡겨져 있다.

---

## 2. 요청이 지나가는 길

```mermaid
flowchart TB
    In["gRPC 요청"] --> Auth["인증 인터셉터<br/>유저 JWT / 서비스 JWT 분기"]
    Auth --> H["handler<br/>입출력 변환"]
    H --> U["usecase<br/>규칙과 검증"]
    U --> R["repository → Cassandra / R2"]
    U --> M["전달 큐 → 접속 중인 기기"]
    U --> Red["Redis: presence · 캐시"]
    U --> C["client → api"]
```

- **인증이 먼저다.** 핸들러는 유저 정보가 이미 컨텍스트에 있다고 가정한다. 토큰 검증 방식은 [api-chat.md](../architect/api-chat.md)에 있다.
- **핸들러에는 판단이 없다.** 검증 레이어가 따로 없어서 입력 검증은 usecase나 그 아래에서 한다.

> ⚠ 유저 조회(`GetUserByID`)는 `GetUsers` 응답이 비었는지 보지 않고 `Users[0]`을 읽는다. 지금은 api가 없는 id에 에러를 주므로 닿지 않는다. api가 빈 응답을 주게 바뀌면 패닉이 난다. 이 조회는 인증 인터셉터 안에서 돌고, recovery 인터셉터는 인증 **뒤에** 체인돼 있어 프로세스가 죽는다 ([이슈 기록](../../issue/2026-07-19-signaling-unknown-user-panic.md)).

---

## 3. 등록하는 서비스

`chat.v1.ChatService`(앱)와 `chat_store.v1.ChatStoreService`(api) 둘이다. 여기에 gRPC 리플렉션을 켠다.

`pkg/gen`에는 auth, dm, friend, signaling 같은 다른 서비스의 코드도 있다. proto를 통째로 생성해서 딸려온 것이고 chat은 구현하지 않는다.

---

## 4. 용어

| 용어 | 뜻 |
| --- | --- |
| 채널 (channel) | 대화가 오가는 단위. chat은 `channel_id`(`int64`)만 알고 누가 속했는지는 모른다. 만들고 지우는 것은 api다 |
| 메시지 (message) | 채널에 쌓이는 한 건. 본문(`content`)과 첨부(`file`)를 가진다. ID는 snowflake이고 그 값이 시간 순서다 |
| 메시지 상태 (`MessageStatus`) | `NONE`, `MODIFIED`, `DELETED`. 저장하는 상태가 아니라 **스트림으로 보내는 이벤트의 종류**다 |
| 유저 (user) | api가 원본을 가진 계정. chat은 사본을 읽기만 한다 |
| 기기 (device) | 접속 단위. JWT의 `deviceId` claim이 식별자다. 전달 큐는 기기 단위, 푸시 판정은 유저 단위다 |
| 온라인 (online) | 그 기기의 전달 큐가 열려 있다는 뜻. 로그인, 앱 실행, 방을 보고 있음과 다르다 ([presence-and-streaming.md](presence-and-streaming.md)) |
| key | R2 객체 이름(`uuid.확장자`). DB에 저장하는 값이다 |
| presigned URL | key로 그때그때 발급하는 임시 URL. 저장하지 않는다. 클라이언트가 받는 값이다 |
| 유저 JWT / 서비스 JWT | 앱의 요청과 서버 간 호출을 검증하는 두 경로. 유저 경로만 컨텍스트에 유저를 넣는다 |
| `*_store` 서비스 | 서버 간 조회 API의 이름 규칙. 이름으로 방향을 알 수 없다. `chat_store`는 chat이 **구현**하고, `user_store`, `device_store`, `dm_store`는 chat이 **호출**한다 |

### 헷갈리는 짝

| 짝 | 차이 |
| --- | --- |
| `DirectMessage`와 `Message` | 앞은 저장 표현(Cassandra 행, `Filepath`는 key), 뒤는 전달 표현(스트림과 푸시, `Filepath`는 URL)이다. 이름의 Direct는 1:1 전용이라는 뜻이 아니다 |
| `status` 컬럼과 `MessageStatus` | 컬럼은 항상 `0`이고 enum은 스트림 이벤트 종류다 |
| 채널 ID와 기기 ID | 채널은 `int64`, 기기는 문자열이다 |
| 유저 ID의 타입 | proto와 JWT에서는 숫자, `channel_messages.user_id`는 문자열이다 |

---

## 5. 데이터

```mermaid
flowchart TB
    subgraph own["chat이 원본을 가진 것"]
        CS[("Cassandra<br/>channel_messages<br/>channel_read_cursors")]
        R2[("R2<br/>첨부 객체")]
        PR[("Redis<br/>presence:user:{id}")]
    end
    subgraph cache["캐시: 원본은 api"]
        ALL[("Redis<br/>channel:{id}:all_users")]
        USR[("Redis<br/>user:{id}")]
    end
    subgraph mem["프로세스 메모리"]
        Q["전달 큐<br/>userID → deviceID"]
    end
```

컬럼 정의의 정본은 [`backend/chat/erd.cql`](../../../backend/chat/erd.cql)이다.

> ⚠ 스키마는 `erd.cql`을 사람이 적용한다. 마이그레이션 도구도 적용 이력도 없다. 테이블이나 컬럼을 추가하면 서버를 배포하기 전에 환경마다 적용한다. `channel_read_cursors`가 없으면 `MarkAsRead`와 `GetUnreadCounts`가 실패한다.

### `channel_messages` — 메시지

- **파티션은 `channel_id`, 정렬은 `id DESC`다.** 한 채널의 메시지가 한 파티션에 모인다. 최신 1건은 `LIMIT 1`, 과거 조회는 `id < ?`로 끝난다. 정렬 절이 필요 없다.
- `user_id`가 `text`다. 그래서 도메인 타입도 문자열이고, 숫자가 필요한 곳에서 파싱한다. 채널 미리보기는 파싱에 실패하면 그 채널을 응답에서 뺀다.
- `file`에는 R2 key를 넣는다. URL이 아니다.

> ⚠ `status` 컬럼은 insert할 때 `0`으로 넣고 아무도 갱신하지 않는다. 수정과 삭제는 행 자체를 바꾼다. 이 컬럼으로 상태를 판단하지 않는다.

### 읽은 위치 — `channel_read_cursors`

- **파티션은 `user_id`다.** 파티션 하나만 읽으면 그 유저의 모든 채널 읽은 위치가 나온다. 여기서는 `user_id`가 `bigint`다.
- 쓰기는 `ChatService/MarkAsRead` 하나다. 더 큰 값일 때만 덮어쓰고(LWT 아님), 미래 ID는 거부한다.
- 안 읽은 수는 저장하지 않는다. 요청이 올 때 센다 ([api-chat.md](../architect/api-chat.md)). 삭제는 행 삭제라서 자동으로 빠진다.

### Redis 키

| 키 | 타입 | 값 | 쓰는 쪽 | 만료 |
| --- | --- | --- | --- | --- |
| `user:{id}` | String | 유저 JSON | api. chat은 읽기만 한다 | api가 정한다 |
| `channel:{id}:all_users` | Set | 기기 JSON | chat. `device_store` 응답을 적재한다 | 키 단위 10분 |
| `presence:user:{id}` | ZSET | 멤버 `{instanceID}:{subscriptionID}`, score는 만료 시각(ms) | chat | 멤버와 키 모두 60초. 20초마다 갱신 |

- `user:{id}`의 값 모양과 키 접두는 서버 간 계약이다 ([architect/overview.md](../architect/overview.md)).
- `presence:user:{id}`는 **다른 인스턴스의 FCM 판정에만** 쓴다 ([presence-and-streaming.md](presence-and-streaming.md#다른-인스턴스는-redis-presence로-본다)). 필드 만료를 ZSET score로 하므로 `HEXPIRE`(Redis 7.4)가 필요 없다.

### R2와 전달 큐

- R2 객체 이름은 `uuid + 확장자`뿐이다. 채널과 유저가 key에 없다 ([file-storage.md](file-storage.md)).
- 전달 큐는 프로세스 메모리의 채널(`chan`)이다. 지금 연결된 기기의 목록이면서 전달 중인 메시지의 버퍼다. 재시작하면 사라지고 인스턴스 간에 공유되지 않는다.

---

## 6. 검사와 mock

> ⚠ CI와 린터가 없다. `backend/chat/.github/workflows/go.yaml`은 저장소 루트의 `.github/workflows/`에 있지 않아 GitHub Actions가 읽지 않는다.

> ⚠ `internal/usecase/mocks`의 `mock_UserUsecase`, `mock_FcmSender`, `mock_DeviceStoreServiceClient`, `mock_UserReader`는 `.mockery.yaml`에 없어 재생성되지 않는다. 앞의 셋은 테스트가 쓴다. `mock_UserReader`는 인터페이스가 없어졌고 쓰는 곳도 없다.

---

## 함께 볼 문서

- [architect/overview.md](../architect/overview.md): 서버 3개의 구성과 공유 Redis 키
- [api-chat.md](../architect/api-chat.md): api와 주고받는 것
- [proto-workflow.md](../architect/proto-workflow.md): proto를 바꾸는 절차
