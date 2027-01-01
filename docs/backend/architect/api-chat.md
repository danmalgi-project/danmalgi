# api ↔ chat 계약

api와 chat은 **양방향**으로 부른다. chat이 api의 `user_store`, `device_store`, `dm_store`를 부르고, api가 chat의 `chat_store`를 부른다. 이름이 모두 `*_store`라서 방향을 헷갈리기 쉽다.

| 항목 | 내용 |
| --- | --- |
| 상태 | **완료** — 이 절차 이전에 구현된 동작을 정리한 문서. 빈틈을 고치는 변경은 새 제안으로 한다 |
| 확인 | api ✅ · chat ✅ · signaling 해당 없음 |

---

## 1. 큰 그림

```mermaid
flowchart TB
    App["앱"]
    API["api<br/>채널 · 유저 · 디바이스"]
    CHAT["chat<br/>메시지 · 푸시"]

    App -->|"① 채널 목록 (+마지막 메시지 · 안 읽은 수)"| API
    App -->|"② ReceiveMessage 스트림 구독"| CHAT
    App -->|"③ SendMessage"| CHAT
    App -->|"④ MarkAsRead (읽은 위치)"| CHAT
    API -->|"chat_store.GetLastMessages · GetUnreadCounts"| CHAT
    CHAT -->|"user_store.GetUsers · device_store.GetChannelDevices"| API
    CHAT -.->|"dm_store.GetChannelNames (호출부 없음)"| API
```

| 서비스 | 구현 | 호출 | 쓰이는 곳 |
| --- | --- | --- | --- |
| `user_store.v1` | api | chat | 메시지 작성자 정보, 인증할 때 유저 조회 |
| `device_store.v1` | api | chat | 실시간 전달 대상과 푸시 대상 |
| `dm_store.v1` | api | chat | 없음. chat은 클라이언트만 만들어 둔다 |
| `chat_store.v1` | **chat** | api | 채널 목록의 마지막 메시지, 안 읽은 수 |

> ⚠ `dm_store`는 api가 서버를 구현했지만 chat이 부르지 않는다. 그래서 푸시 제목에 채널 이름이 없다.

**api는 메시지 경로에 끼어들지 않는다.** 앱이 chat을 직접 호출한다. 저장, 전달, 수정, 삭제, 첨부 파일은 모두 chat 소관이다.

---

## 2. 유저 조회 — `user_store`와 Redis `user:{id}`

chat은 메시지의 작성자 정보와 인증 단계의 유저 정보를 두 경로로 얻는다.

1. Redis `user:{id}`를 GET 또는 MGET한다.
2. 없으면 `user_store.GetUsers`를 부른다.

`user:{id}`의 값 모양, URL 조립 규칙, 키 접두는 [overview.md](overview.md#userid)가 정본이다. chat 쪽에서 따라오는 조건은 이렇다.

- **히트율과 신선도는 api에 달렸다.** chat은 이 키에 쓰지 않는다. chat의 미스로 `GetUsers`가 불리면 api가 결과를 2분 TTL로 `user:{id}`에 적재한다. 그래서 다음 조회는 히트한다.
- **chat은 캐시를 무효화하지 않는다.** 프로필이 늦게 반영되면 api에서 고친다. api는 프로필 이미지를 바꾸면 `user:{id}`를 지운다.
- chat은 등장한 유저 id를 모아 `GetUsers`를 한 번만 부른다.
- `GetUsers`는 요청한 id 중 하나라도 없으면 통째로 `NOT_FOUND`다. 그러면 chat의 일괄 조회도 실패한다 ([api-signaling.md](api-signaling.md#4-user_storegetusers가-유저를-돌려주지-않으면-연결을-거부한다)).

---

## 3. 인증 경계

### chat으로 들어오는 호출

chat은 들어오는 호출을 **메서드 이름으로 갈라** 다르게 검증한다.

```mermaid
flowchart TB
    In["gRPC 요청"] --> Q{"FullMethod가<br/>/chat_store.v1.ChatStoreService/로<br/>시작하는가"}
    Q -- 예 --> S["서비스 JWT 검증<br/>컨텍스트 주입 없음"]
    Q -- 아니오 --> U["유저 JWT 검증<br/>유저 조회 후 컨텍스트 주입"]
    S --> H["handler"]
    U --> H
```

- 기본값이 유저 인증이다. 분기를 빠뜨려도 **열리는 쪽이 아니라 막히는 쪽으로 틀린다.**
- 서비스 경로는 컨텍스트에 유저를 넣지 않는다. 서버 간 호출에는 사용자가 없다. `chat_store` 핸들러는 유저 컨텍스트를 참조하지 않는다.
- 서비스 JWT는 `SERVICE_JWT_SECRET`으로 HMAC 서명을 검증한다. `service` 또는 `sub` claim이 있어야 한다.
- 유저 경로는 `userId`와 `deviceId` claim을 **둘 다** 요구한다. `deviceId`는 전달 큐의 키(`userID → deviceID`)다.
- 유저 JWT는 api가 발급하고 chat이 `JWT_SECRET`으로 직접 검증한다. **api의 `jwt.secret`과 chat의 `JWT_SECRET`은 같은 값이어야 한다.** 어긋나면 로그인은 되는데 chat 호출이 `UNAUTHENTICATED`가 된다.

chat에 새 서버 간 서비스를 추가하면 **분기 조건도 같이 고친다.** 빠뜨리면 api의 호출이 유저 JWT 경로로 간다.

### api → chat: 유저 JWT를 그대로 전달한다

api의 `JwtForwardingClientInterceptor`가 `GrpcContext.JWT_TOKEN`을 꺼내 `Authorization: Bearer <token>`으로 싣는다. 서버 전용 토큰을 만들지 않는다.

> ⚠ chat은 이 호출을 **서비스 JWT**로 검증한다. api의 유저 JWT는 `sub`가 `"Danmalgi"`라서 chat의 `SERVICE_JWT_SECRET`이 api의 `jwt.secret`과 **같을 때만** 통과한다.
>
> - 두 값이 다르면 `chat_store` 호출이 모두 `UNAUTHENTICATED`가 된다. api는 실패를 삼키므로 "마지막 메시지가 비고 안 읽은 수가 늘 0"으로만 보인다 ([5절](#5-채널-미리보기--getlastmessages)).
> - 두 값이 같으면 **아무 유저의 JWT로도 `chat_store`를 부를 수 있다.** `chat_store`는 `chat.v1`과 같은 포트에 있고, `GetUnreadCounts`는 요청의 `user_id`를 그대로 믿는다. [이슈 #17](https://github.com/danmalgi-project/danmalgi/issues/17)
>
> secret 환경변수 이름, 서명 알고리즘, claim 이름, metadata 스킴은 api와 chat이 아직 합의하지 않았다. chat은 검증 로직을 `pkg/util/token`에 모아 두었다.

> ⚠ 유저 컨텍스트가 없는 곳에서는 이 호출이 인증에 실패한다. 배치 작업이나 internal RPC 안에서 `chat_store`를 부르면 토큰 없이 나간다.

### chat → api: 토큰이 실리지 않는다

chat이 유저 토큰을 실어 **유저 권한으로 대리 호출**하는 것이 설계 의도다. 인터셉터와 테스트는 있다. 그런데 **api 커넥션을 만드는 코드에서 인터셉터가 주석 처리돼 있다.**

> ⚠ 그래서 `GetChannelDevices`, `GetUsers` 호출에 토큰이 실리지 않는다. 들어온 metadata는 자동으로 전파되지 않는다. 지금 동작하는 것은 api의 internal이 열려 있어서다 ([grpc-contract.md](grpc-contract.md#3-인증-라우팅)).

---

## 4. 디바이스와 푸시 대상 — `device_store`

푸시는 chat이 보낸다. api는 **대상 디바이스를 제공**한다.

```mermaid
sequenceDiagram
    participant C as 앱
    participant CH as chat
    participant DB as Cassandra
    participant R as Redis
    participant A as api
    participant F as FCM

    C->>CH: SendMessage
    CH->>DB: 메시지 insert
    CH->>R: channel:{id}:all_users 조회
    alt 캐시 미스
        CH->>A: device_store.GetChannelDevices(channelId)
        A-->>CH: [Device(userId, deviceId, fcmToken)]
        CH->>R: 10분 TTL로 적재
    end
    CH->>C: ReceiveMessage 스트림 전달
    Note over CH,F: 이하 goroutine, best-effort
    CH->>F: 오프라인 기기에 멀티캐스트
```

- 이 기기 목록이 **스트림 전달 대상과 FCM 후보를 모두 정한다.** presence는 FCM 후보를 줄이기만 한다 ([push-delivery.md](../chat/push-delivery.md)).
- `GetChannelDevices`는 메시지를 저장한 뒤 동기 경로에서 부른다. 요청 취소와 분리한 컨텍스트(`context.WithoutCancel`)에 3초 상한을 건다. 실패하면 발신자에게만 전달한다. 저장은 이미 끝났으므로 에러를 돌려주지 않는다.

### api의 `GetChannelDevices`가 보장하는 것

- 채널 참여자 전원의 **모든 디바이스**를 돌려준다.
- **필터링하지 않는다.** 발신자 제외와 온라인 제외는 chat이 한다.
- 목록의 정확성은 api의 `devices` 테이블에 달렸다 ([api/overview.md](../api/overview.md)).

> ⚠ 기기 행은 `UpsertFcmToken`을 부를 때만 생긴다. 참여자에게 기기 행이 하나도 없으면 chat은 그 사람이 멤버인 줄 모른다. FCM뿐 아니라 **`ReceiveMessage` 스트림으로도 메시지가 가지 않는다.** 발신자 본인만 예외다. [이슈 #15](https://github.com/danmalgi-project/danmalgi/issues/15)

### 온라인/오프라인은 api가 모른다

온라인 여부는 chat이 전달 큐를 기준으로 판정한다 ([presence-and-streaming.md](../chat/presence-and-streaming.md)). 접속 상태를 묻는 요구가 오면 chat 소관이다.

### 멤버십 변경 시 캐시 삭제 (api 담당, 적용 예정)

채널 멤버가 바뀌면 **api가 `channel:{id}:all_users`를 지운다(DEL).** 다음 메시지에서 캐시 미스가 나고 chat이 `GetChannelDevices`로 최신 목록을 다시 받는다. chat은 바꿀 것이 없다.

| 시점 | 지우지 않으면 (TTL 10분 만료까지) |
| --- | --- |
| 채널 나가기 (`LeaveDirectMessageChannel`) | 나간 유저에게 그 채널의 새 메시지가 **스트림과 FCM으로 계속 간다** (본문 노출) |
| 기존 채널에 멤버 추가 | 들어온 유저가 스트림도 FCM도 **받지 못한다** |
| 채널 생성 | 해당 없음. 보통 캐시가 아직 없다 |

> 기기 등록이나 FCM 토큰 변경도 같은 캐시에 들어 있다. 그때도 그 유저가 속한 채널의 키를 지우면 반영이 빨라진다. 필수는 아니다.

> ⚠ 적용 전에는 위 표의 지연이 남는다. 클라이언트는 방에 들어갈 때 `GetPreviousMessages`로 보완하고 나간 방의 이벤트는 무시한다 ([chat-message-delivery.md](../../architect/chat-message-delivery.md)).

---

## 5. 채널 미리보기 — `GetLastMessages`

api가 채널 목록을 그릴 때 부르는 `chat_store.v1/GetLastMessages`의 규칙이다.

### chat이 보장하는 것

- 채널 id 목록을 받아 채널마다 최신 1건을 돌려준다. 요청 상한은 500개, 내부 병렬은 16이다.
- 개별 채널의 조회 에러, 빈 채널, 작성자 id 파싱 실패는 **그 채널만 응답에서 뺀다.** RPC는 성공한다. 채널 하나가 실패했다고 목록 전체가 비면 안 되기 때문이다.
- 본문 없이 첨부만 있는 메시지의 `content`는 `"file"` **토큰**이다. 저장된 key만으로는 원래 타입을 믿을 수 없어 이미지, 동영상, 파일을 구분하지 않는다. api는 이 토큰을 바꾸지 않고 앱에 그대로 넘긴다.
- 응답 순서는 요청 순서와 무관하다.

> ⚠ api는 **"메시지가 없는 채널"과 "이번에 못 가져온 채널"을 구분할 수 없다.** 둘 다 빈 미리보기가 된다. Cassandra가 불안정하면 멀쩡한 대화가 빈 방으로 보인다.

### api가 지키는 것

**규칙 1 — RPC당 1콜.** 채널 목록 한 번에 `GetLastMessages`와 `GetUnreadCounts`를 한 번씩 부른다. 반복문 안에서 원격 호출하지 않는다.

**두 호출을 병렬로 돌리지 않는다.** JWT 전달([3절](#3-인증-경계))이 `io.grpc.Context`에 기대는데, `CompletableFuture` 기본 풀 같은 다른 스레드에는 Context가 전파되지 않는다. 토큰이 비어 나가고, 실패는 규칙 2에 묻혀 "안 읽은 수가 늘 0"으로만 보인다.

**규칙 2 — graceful degrade.** `StatusRuntimeException`을 잡아 빈 맵을 쓴다. 목록은 뜨고 마지막 메시지가 비거나 안 읽은 수가 0이 된다. 두 RPC는 따로 degrade된다. 이것은 **의도한 가용성 설계**다. 없애면 chat 장애가 DM 탭 전체 장애가 된다.

> ⚠ degrade는 에러가 돌아올 때만 작동한다. api는 이 호출에 자체 데드라인을 걸지 않는다. chat이 응답하지 않으면 목록 요청도 기다린다.

**규칙 3 — 빈 채널은 응답에 없다.** `lastMessages.get(channelId)`는 `null`일 수 있고, proto에서는 unset으로 나간다.

---

## 6. 안 읽은 메시지 수 — `GetUnreadCounts`

api가 `DirectMessageChannelListItem.unread_count`를 채울 때 부른다. 읽은 위치와 개수 계산은 메시지를 가진 chat이 한다. 앱은 `chat.v1.ChatService/MarkAsRead`로 읽은 위치를 chat에 **직접** 올린다 ([chat/overview.md](../chat/overview.md)).

- 요청은 `user_id`와 채널 목록이다. 채널마다 `joined_at`을 선택으로 받는다. 상한은 500개, 내부 병렬은 16이다.
- 채널마다 읽은 위치와 `joined_at` 중 뒤의 것 이후의 메시지를 **본인 메시지를 빼고** 센다. 둘 다 없으면 채널 처음부터 센다.
- `count`는 최대 100이다. 100은 99를 넘었다는 뜻이고 클라이언트는 "99+"로 그린다. 상한에 닿으면 세기를 멈추므로 비용이 늘지 않는다. `truncated` 플래그를 따로 두지 않는 이유는 필드가 둘이면 어긋난 조합이 생겨서다.
- **개별 채널 실패는 응답에서 뺀다.** api는 빠진 채널을 0으로 다룬다. 읽은 위치 조회가 실패하면 RPC 전체가 실패한다.
- 응답 순서는 요청 순서와 무관하다.
- 요청이 500개를 넘으면 chat이 `INVALID_ARGUMENT`를 준다. api는 규칙 2에 따라 **전 채널을 0으로** 내보낸다. `GetLastMessages`도 상한이 같아 마지막 메시지도 함께 빈다. 나눠 보내지 않는 것은 "RPC당 1콜"을 지키려는 것이다.

### `joined_at`은 멤버십의 가입 시각이다

`users.created_at`(계정 생성 시각)이 아니라 **그 채널의 멤버십(UDMC) 행이 생긴 시각**을 보낸다. 이 값이 있어야 대화 중인 방에 새로 들어온 유저가 가입 전 메시지를 안 읽음으로 보지 않고, 나갔다 다시 들어온 유저의 예전 읽은 위치가 무시된다. `joined_at`이 null인 행은 필드를 비워 보낸다. epoch으로 채우지 않는다.

> ⚠ 지금은 효과가 없다. 기존 방에 멤버를 추가하는 RPC가 없어 모든 멤버가 빈 방에서 시작하고, `joined_at`을 보내지 않아도 결과가 같다. 초대 기능이 생기면 반드시 보내야 한다. 기존 행의 백필은 [dm-channel.md](../api/dm-channel.md)에 있다.

---

## 7. 운영 경계

> ⚠ api ↔ chat 커넥션은 평문이다. chat → api는 insecure credentials로 연결하고, api → chat에는 TLS 설정이 없다.

> ⚠ 장애 격리가 부분적이다. chat은 api 커넥션 하나를 공유하고 재시도 정책과 서킷브레이커가 없다. chat이 api 호출에 직접 거는 상한은 `GetChannelDevices`의 3초뿐이다.

> ⚠ 도메인 에러 코드가 클라이언트에 가지 않는다. chat의 에러 코드를 gRPC status로 옮기는 미들웨어가 주석 처리돼 있다.

> ⚠ api가 쓸 chat 서버 주소는 예제 설정(`application-example.yaml`)의 `static://localhost:8082`뿐이다. 운영 값은 저장소에 없다.

---

## 8. 알려진 빈틈

서버 사이에 걸친 빈틈의 색인이다. api 내부의 빈틈은 [api/README.md](../api/README.md)에 있다.

| 항목 | 어디 |
| --- | --- |
| api → chat 호출을 유저 JWT로 하고 chat은 서비스 JWT로 검증한다 | [3절](#api--chat-유저-jwt를-그대로-전달한다), [이슈 #17](https://github.com/danmalgi-project/danmalgi/issues/17) |
| chat → api 토큰 전파가 꺼져 있다 | [3절](#chat--api-토큰이-실리지-않는다) |
| api ↔ chat 커넥션이 평문이다 | [7절](#7-운영-경계) |
| 재시도와 서킷브레이커가 없다 | [7절](#7-운영-경계) |
| api → chat 호출에 데드라인이 없다 | [5절](#api가-지키는-것) |
| 기기 행이 없는 참여자는 실시간 메시지도 받지 못한다 | [4절](#api의-getchanneldevices가-보장하는-것), [이슈 #15](https://github.com/danmalgi-project/danmalgi/issues/15) |
| 멤버가 바뀌어도 최대 10분 동안 이전 목록으로 전달한다 | [4절](#멤버십-변경-시-캐시-삭제-api-담당-적용-예정) |
| 미리보기 부분 실패를 빈 채널과 구분할 수 없다 | [5절](#chat이-보장하는-것) |
| `dm_store`를 부르지 않아 푸시 제목에 채널 이름이 없다 | [1절](#1-큰-그림) |
| 도메인 에러 코드가 status로 나가지 않는다 | [7절](#7-운영-경계) |
| 운영 chat 서버 주소가 저장소에 없다 | [7절](#7-운영-경계) |

---

## 함께 볼 문서

- [overview.md](overview.md): 서버 구성, 공유 Redis 키
- [grpc-contract.md](grpc-contract.md): proto 소유권과 인증 라우팅
- [proto-workflow.md](proto-workflow.md): 이 계약의 proto를 바꾸는 절차
- [chat-message-delivery.md](../../architect/chat-message-delivery.md): 앱이 chat 스트림을 여닫는 규칙
- [push-delivery.md](../chat/push-delivery.md): chat이 `device_store` 응답을 쓰는 방법
- [dm-channel.md](../api/dm-channel.md): api의 채널과 참여자
