# api ↔ chat 계약

api 와 chat 은 **양방향**으로 부른다. chat 이 api 의 API 셋을 부르고, api 가 chat 의 API 하나를 부른다.
이름이 다 `*_store` 라서 방향을 헷갈리기 쉽다.

메시지 본문은 api 에 없다. 그럼에도 api 가 메시징에 깊이 관여하는 이유와, 그 접점에서 양쪽이 무엇을 보장해야 하는지 다룬다.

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
|---|---|---|---|
| `user_store.v1` | api | chat | 메시지 작성자 정보, 인증 시 유저 조회 |
| `device_store.v1` | api | chat | 푸시 대상 디바이스 |
| `dm_store.v1` | api | chat | **없음** (chat 쪽 클라이언트만 배선) |
| `chat_store.v1` | **chat** | api | 채널 목록의 마지막 메시지, 안 읽은 메시지 수 |

`chat_store` 만 chat 이 서버다. 그래서 인증도 반대 방향으로 동작한다 (→ [3절](#3-인증-경계)).

**api 는 메시지 경로에 끼어들지 않는다.** 앱이 chat 을 직접 호출한다.
`proto/danmalgi/chat/v1/chat.proto` 에 `java_package` 가 없는 이유다 — api 는 그 서비스를 구현하지 않는다.
저장, 브로드캐스트, 수정, 삭제, 파일은 전부 chat 소관이다.

---

## 2. 유저 조회 — `user_store` 와 Redis `user:{id}`

chat 은 메시지를 돌려줄 때 작성자 정보가 필요하고, 인증 단계에서도 유저를 조회한다. 두 경로로 얻는다.

1. Redis `user:{id}` 직접 GET / MGET
2. 미스면 `user_store.GetUsers` gRPC

### `user:{id}` 는 캐시가 아니라 계약이다

| | |
|---|---|
| 쓰기 주체 | **api 단독.** chat 은 읽기 전용이고 write-back 도 하지 않는다 |
| TTL | 2분 (`RedisConfig` 의 `cacheConfigs.put("user", ...)`, `GetUsers` 가 직접 적재할 때도 `expire` 2분) |
| 키 접두 | `computePrefixWith(cacheName -> cacheName + ":")` → `user:{id}` (기본값 `user::{id}` 가 아니다) |
| 값 | `User` JSON. `profile_image_url` 은 **조립된 public URL** |

여기서 따라오는 책임:

- **히트율과 신선도를 chat 이 통제할 수 없다.** 전적으로 api 의 쓰기 시점과 TTL 에 달렸다.
  chat 의 캐시 미스로 `GetUsers` 가 불리면 api 가 그 결과를 `user:{id}` 에 다시 적재하므로(`UserService.getUsers`),
  chat 이 캐시에 쓰지 않아도 다음 조회부터는 히트한다.
- **무효화 수단이 chat 쪽에 없다.** 탈퇴·차단·프로필 변경이 늦게 반영되면 api 의 문제다
  (api `UserService.uploadProfile` 이 `redisTemplate.delete("user:" + userId)` 로 지우는 이유).
- **값 모양을 바꾸면 chat 이 깨진다.** api 가 `applyPublicProfileImageUrl` 을 캐시 적재 **전에**
  호출하는 것은 이 계약을 지키기 위해서다. signaling 도 같은 키를 읽는다 ([api-signaling.md](api-signaling.md)).

> `computePrefixWith` 를 지우면 키가 `user::{id}` 가 되어 **chat 의 캐시 히트가 0%** 가 된다.
> 장애가 나지 않고 조용히 gRPC 폴백만 늘기 때문에 발견이 늦다.

### 왜 유저를 미리 모아서 묻나

메시지 목록을 그리려면 작성자 정보가 필요한데, 한 화면에 같은 사람이 여러 번 나온다.
작성자별로 따로 물으면 N+1 이 되므로 chat 은 **등장한 유저 ID 를 모아 한 번에** 조회한다.
반환 맵의 키는 캐시 키가 아니라 **원본 유저 ID 문자열**이다 — 이 규약을 깨면 조회 측에서
조용히 nil 작성자가 섞인다.

---

## 3. 인증 경계

### chat 으로 들어오는 호출

chat 은 들어오는 호출을 **메서드 이름으로 갈라서** 다르게 검증한다.

```mermaid
flowchart TB
    In["gRPC 요청"] --> Q{"FullMethod 가<br/>/chat_store.v1.ChatStoreService/ 로<br/>시작하는가"}
    Q -- 예 --> S["서비스 JWT 검증<br/>컨텍스트 주입 없음"]
    Q -- 아니오 --> U["사용자 JWT 검증<br/>유저 조회 후 컨텍스트 주입"]
    S --> H["handler"]
    U --> H
```

- 기본값이 사용자 인증이다. 분기를 빠뜨려도 **열리는 쪽이 아니라 막히는 쪽으로 틀린다.**
- 서비스 경로는 컨텍스트에 유저를 넣지 않는다. 서버 간 호출에는 사용자가 없기 때문이다.
  그래서 private 핸들러는 사용자 컨텍스트를 참조하면 안 된다.
- 서비스 JWT 는 `SERVICE_JWT_SECRET` 으로 HMAC 서명을 검증하고, `service` 또는 `sub` claim 이 있어야 한다.
- 사용자 경로는 토큰의 `userId` 와 `deviceId` claim 을 **둘 다** 요구한다. `deviceId` 는
  전달 큐의 키(`userID → deviceID`)라서 도메인상 필수다.

새 private 서비스를 chat 에 추가할 때는 **분기 조건도 같이 고쳐야 한다.** 빠뜨리면 api 의 호출이
사용자 JWT 경로로 가서 인증에 실패한다.

### api → chat: 사용자 JWT 를 그대로 전달한다

api 의 `JwtForwardingClientInterceptor` 가 `GrpcContext.JWT_TOKEN` 을 꺼내
`Authorization: Bearer <token>` 으로 싣는다. 서버 전용 토큰을 새로 만들지 않는다.

> ⚠ chat 은 이 경로를 **서비스 JWT** 로 검증한다. api 의 사용자 JWT 는 `sub` 가 `"Danmalgi"` 라서
> chat 의 `SERVICE_JWT_SECRET` 이 api 의 JWT 시크릿과 **같을 때만** 통과한다.
> 두 값을 따로 돌리면 `chat_store` 호출이 모두 `UNAUTHENTICATED` 가 되고,
> api 는 그 실패를 degrade 로 삼켜서 "마지막 메시지가 비고 안 읽은 수가 늘 0" 으로만 보인다 ([5절](#5-채널-미리보기--getlastmessages)).

> ⚠ 유저 컨텍스트가 없는 경로에서는 이 호출이 인증에 실패한다.
> 배치 작업이나 internal RPC 안에서 `getLastMessages` 를 부르면 토큰이 비어 나간다.

### chat → api: 토큰이 실리지 않는다

chat 이 나가는 호출에 사용자 토큰을 실어 **사용자 권한으로 대리 호출**하는 것이 설계 의도다.
인터셉터도 있고 테스트도 있다. 그런데 **인터셉터가 커넥션 생성 코드에서 주석 처리돼 있다.**

```go
// backend/chat/internal/client/client.go
grpc.NewClient(url,
    grpc.WithTransportCredentials(insecure.NewCredentials()),
    // grpc.WithChainUnaryInterceptor(UnaryTokenForwardInterceptor),
    // grpc.WithChainStreamInterceptor(StreamTokenForwardInterceptor),
)
```

결과적으로 `GetChannelDevices`, `GetUsers` 등 모든 호출에 토큰이 실리지 않는다.
들어온 metadata 는 자동 전파되지 않는다.
api 가 `*_store` API 에 인증을 요구하기 시작하면 **chat 의 유저 조회부터 깨진다.**
지금 동작하는 이유는 api 쪽 internal API 가 아직 열려 있기 때문이다
([grpc-contract.md](grpc-contract.md#3-인증-라우팅)).

FCM 발송은 요청 응답 뒤에 고루틴으로 돌기 때문에, 요청 컨텍스트를 그대로 쓰면 응답과 동시에 취소된다.
그래서 **토큰만 떼어 새 background 컨텍스트**에 붙인다. 대신 그 컨텍스트에는 데드라인이 없다.

---

## 4. 디바이스와 푸시 대상 — `device_store`

푸시는 chat 이 보낸다. api 는 **대상 디바이스를 제공**할 뿐이다.

```mermaid
sequenceDiagram
    participant C as 클라이언트
    participant CH as chat
    participant A as api
    participant F as FCM

    C->>CH: SendMessage
    CH->>CH: channel:{id}:all_users 조회
    alt all_users 캐시 미스
        CH->>A: device_store.GetChannelDevices(channelId)
        A-->>CH: [Device(userId, deviceId, fcmToken)]
    end
    CH->>CH: Cassandra 저장 + 스트림 전달
    Note over CH: 이하 goroutine, best-effort
    CH->>F: 오프라인 디바이스에만 멀티캐스트
```

chat 은 채널에 속한 디바이스와 FCM 토큰을 Redis `channel:{id}:all_users` 에 10분 TTL 로 캐시한다.
이 목록이 **스트림 전달 대상과 FCM 후보를 모두 정한다** — presence 는 후보를 줄이기만 한다
([push-delivery.md](../chat/03-integration/push-delivery.md#2-대상은-캐시에서-온다)).
`GetChannelDevices` 는 메시지 전달 직전의 동기 경로(요청 컨텍스트)에서 불린다.

### api 의 `GetChannelDevices` 가 하는 일

```java
// DeviceService
채널의 UDMC 행 → userId 목록 → 그 유저들의 devices 전부
```

- **필터링하지 않는다.** 발신자 본인 제외, 온라인 제외는 chat 몫이다.
- 한 유저의 **모든 디바이스**를 돌려준다.
- 여기 결과가 비면 푸시가 통째로 사라진다. 채널 참여자(UDMC)가 정확해야 푸시가 정확하다.

### 온라인/오프라인은 api 가 모른다

판정은 chat 이 한다. 메시지를 그 기기의 `ReceiveMessage` 전달 큐에 넣을 수 있으면 온라인이고,
한 기기에도 넣지 못한 유저의 기기가 FCM 대상이다. 다른 인스턴스에 붙은 기기는 Redis `presence:user:<id>` 로 확인한다
([presence-and-streaming.md](../chat/02-domain/presence-and-streaming.md)).

> api 코드 어디에도 "온라인" 개념이 없는 것이 정상이다.
> 접속 상태를 물어보는 요구가 오면 chat 소관이다.

### 멤버십 변경 시 캐시 삭제 (api 담당, 적용 예정)

채널 멤버가 바뀌면 **api 가 `channel:{id}:all_users` 를 지운다(DEL).** 다음 메시지에서 캐시 미스가 나고
chat 이 `GetChannelDevices` 로 최신 목록을 다시 받아 캐시한다. chat 은 바꿀 것이 없다.

| 시점 | 지우지 않으면 (TTL 10분 만료까지) |
|---|---|
| 채널 나가기 (`LeaveDirectMessageChannel`) | 나간 유저에게 그 채널의 새 메시지가 **스트림과 FCM 으로 계속 간다** (본문 노출) |
| 기존 채널에 멤버 추가 | 들어온 유저가 스트림도 FCM 도 **받지 못한다** |
| 채널 생성 | 해당 없음 — 보통 캐시가 아직 없다 |

> 기기 등록·해제나 FCM 토큰 변경도 같은 캐시에 들어 있으므로, 그때도 그 유저가 속한 채널의 키를
> 지우면 반영이 빨라진다. 이것은 필수는 아니다.

적용되기 전까지는 위 표의 지연이 남는다. 클라이언트는 방에 들어갈 때 `GetPreviousMessages` 로 보완하고
나간 방의 이벤트는 무시한다 ([chat-message-delivery.md](../../architect/chat-message-delivery.md)).

### FCM 토큰 등록 (api)

`AuthService.upsertFcmToken` (`AuthService/UpsertFcmToken`)

```java
deviceJpaRepository.findFirstByDeviceId(deviceId)   // 있으면 토큰 갱신
    .orElseGet(() -> DeviceEntity.of(userEntity, deviceId, fcmToken));
deviceService.putDevice(deviceId, ...);              // Redis device:{deviceId} 갱신
```

- `deviceId` 는 **JWT 클레임에서** 온다. 요청 필드가 아니다.
- pending 유저는 호출할 수 없다 — `devices.user_id` FK 때문에 저장 자체가 불가능하다.
- ⚠ **`devices.device_id` 에 UNIQUE 제약이 없다.** `findFirstByDeviceId` 의 `First` 가 그 증거다.
  같은 deviceId 행이 여러 개면 갱신되지 않는 행이 남아 **죽은 FCM 토큰으로 푸시가 나간다.**
- ⚠ 메서드 이름은 `updateUserIdAndFcmToken` 인데 **`user` 는 갱신하지 않는다.**
  한 기기에서 계정을 바꿔 로그인해도 `devices.user_id` 는 이전 소유자를 가리킨 채로 남는다.
  그러면 **이전 소유자의 채널 푸시가 지금 그 기기를 쓰는 사람에게** 간다. Redis `device:{deviceId}` 에는 새 userId 가 들어가 DB 와도 어긋난다.

---

## 5. 채널 미리보기 — `GetLastMessages`

api 가 채팅 목록을 그릴 때 부르는 `chat_store.v1/GetLastMessages` 의 규칙이다.

### chat 이 보장하는 것

- 채널 ID 목록을 받아 채널마다 최신 1건을 돌려준다. 요청 상한 500개, 내부 병렬 16.
- **부분 실패를 감춘다.** 개별 채널의 조회 에러·빈 채널·작성자 ID 파싱 실패는 로그만 남기고
  그 채널을 응답에서 뺀다. 전체 RPC 는 성공한다.
- 본문 없이 첨부만 있는 메시지의 `content` 는 `"file"` **토큰**으로 대체한다. 이미지·동영상·파일을
  구분하지 않는다 — 저장된 key 만으로는 원래 타입을 신뢰할 수 없어서다.
  사용자에게 보일 실제 문구는 **api 가 정한다.**
- 응답 순서는 요청 순서와 무관하다.

채팅 목록은 한 채널이 실패했다고 화면 전체가 비면 안 되는 종류다. 그래서 되는 만큼 돌려준다.

> ⚠ 대신 **"메시지가 없는 채널" 과 "이번에 못 가져온 채널" 을 api 가 구분할 수 없다.**
> api 는 둘 다 빈 미리보기로 그리게 되고, Cassandra 가 불안정하면 멀쩡한 대화가 빈 방으로 보인다.

### api 가 지키는 것

`backend/api` 의 `chat/client/ChatMessageGrpcClient.java`

```java
GetLastMessagesRequest request = GetLastMessagesRequest.newBuilder()
        .addAllChannelIds(channelIds)   // 채널 전체를 한 요청으로
        .build();
```

**규칙 1 — RPC 당 정확히 1콜.**
채널 수와 무관하게 RPC 마다 원격 호출은 한 번이다. **반복문 안에서 원격 호출하지 않는다.**
목록 한 번에 `GetLastMessages` → `GetUnreadCounts` 순서로 두 번 부른다.

**두 호출을 병렬로 돌리지 않는다.** JWT 전달([3절](#3-인증-경계))이 `io.grpc.Context` 에 기대는데,
`CompletableFuture` 기본 풀 같은 다른 스레드로는 Context 가 전파되지 않는다. 그러면 토큰이 비어
나가고, 그 실패는 규칙 2 의 degrade 에 묻혀 "안 읽은 수가 늘 0" 으로만 보인다.

**규칙 2 — graceful degrade.**

```java
} catch (StatusRuntimeException e) {
    log.warn("... 빈 결과로 degrade");
    return Collections.emptyMap();
}
```

chat 장애가 **채널 목록 조회 실패로 번지지 않는다.** 목록은 뜨고 마지막 메시지만 비거나
안 읽은 수만 0 이 된다. 두 RPC 는 따로 degrade 된다.
이건 예외 처리가 아니라 **의도된 가용성 설계**다. 제거하면 chat 장애가 곧 DM 탭 전체 장애가 된다.

**규칙 3 — 빈 채널은 응답에 없다.**
`lastMessages.get(channelId)` 가 `null` 일 수 있고, 그대로 `DirectMessage.lastMessage` 에 들어간다.
proto 에서는 unset 으로 나간다.

### `last_message` 가 채널 모델 밖에 있는 이유

```protobuf
message DirectMessageChannel {
    reserved 6;
    reserved "last_message";   // DirectMessageChannelListItem 로 이동
}
```

채널 생성·수정 응답에는 마지막 메시지가 없다. **목록 응답에서만** 의미가 있어서
`DirectMessageChannelListItem` 으로 분리했다. 필드 번호는 `reserved` 로 봉인했다.
`unread_count` 도 같은 이유로 `DirectMessageChannelListItem` 에만 있다.

---

## 6. 안 읽은 메시지 수 — `GetUnreadCounts`

api 가 채팅 목록의 `DirectMessageChannelListItem.unread_count` 를 채울 때 부르는
`chat_store.v1/GetUnreadCounts` 의 규칙이다.

읽은 위치(`channel_read_cursors`)와 개수 계산은 메시지를 가진 chat 이 한다.
앱은 `chat.v1.ChatService/MarkAsRead` 로 읽은 위치를 chat 에 **직접** 올리고
([data-model.md](../chat/01-foundation/data-model.md#읽은-위치--channel_read_cursors)),
api 는 목록을 만들 때 `GetUnreadCounts` 로 결과만 받아 붙인다.

- 요청은 `user_id` 와 채널 목록. 채널마다 `joined_at` 을 선택으로 받는다. 상한 500개, 내부 병렬 16.
- 채널마다 `id > max(읽은 위치, joined_at 하한)` 인 메시지를 **본인 메시지 제외**하고 센다.
  읽은 위치도 `joined_at` 도 없으면 채널 처음부터 센다.
- `count` 는 최대 100. 100 이면 99 를 넘었다는 뜻이고 클라이언트는 "99+" 로 그린다.
  상한에 닿으면 멈추므로 안 읽은 메시지가 많아도 비용이 늘지 않는다.
  플래그(`truncated`)를 따로 두지 않는다 — 클라이언트가 상한을 알아야 하는 건 어차피 같고, 필드 둘이면 어긋난 조합이 생긴다.
- **개별 채널 실패는 응답에서 뺀다.** api 는 빠진 채널을 0 으로 다룬다.
  단, 읽은 위치 조회(유저 파티션 1회)가 실패하면 RPC 전체가 실패한다.
- 응답 순서는 요청 순서와 무관하다.
- 요청이 500개를 넘으면 chat 이 `INVALID_ARGUMENT` 를 주고, api 는 규칙 2 에 따라 **전 채널을 0 으로** 내보낸다.
  `GetLastMessages` 도 같은 상한이라 마지막 메시지도 함께 빈다.
  나눠 보내지 않은 이유는 "RPC 당 1콜" 을 유지하려는 것이고, 실제로 500 을 넘는 사용자는 아직 없다.
- chat 이 이 RPC 를 아직 배포하지 않았으면 `UNIMPLEMENTED` → 마찬가지로 0. 그래서 배포 순서는
  chat 의 Cassandra 테이블 → chat → api 지만, api 가 먼저 나가도 목록이 깨지지는 않는다.

### `joined_at` 은 멤버십의 가입 시각이다

`users.created_at`(계정 생성 시각)이 아니라 **해당 채널 멤버십(UDMC) 행이 생긴 시각**을 보낸다.
이 값이 있어야 대화 중인 방에 새로 들어온 유저가 가입 전 메시지까지 안 읽음으로 보지 않고,
나갔다 다시 들어온 유저의 예전 읽은 위치가 무시된다.
`joined_at` 이 null 인 행(컬럼 추가 전 참여)은 필드를 비워 보낸다 — epoch 으로 채우지 않는다.

> ⚠ 지금은 기존 방에 멤버를 추가하는 RPC 가 없어서 모든 멤버가 빈 방에서 시작한다.
> 그래서 `joined_at` 을 보내지 않아도 결과가 같다. 초대 기능이 생기면 반드시 보내야 한다.

---

## 7. 메시지 수정·삭제

`MessageStatus` (`NONE` / `MODIFIED` / `DELETED`) 는 `ReceiveMessageResponse` 에 실려 온다.
**chat 이 스트림으로 알린다.** api 는 관여하지 않는다.
채널 목록의 마지막 메시지가 삭제된 경우의 처리도 chat 소관이다.

---

## 8. 알려진 빈틈

| 항목 | 현재 상태 |
|---|---|
| api → chat 인증 | **어긋나 있다** — api 는 사용자 JWT 를 보내고 chat 은 서비스 JWT 로 검증한다. 두 시크릿이 같을 때만 통한다 ([3절](#api--chat-사용자-jwt-를-그대로-전달한다)) |
| 서비스 JWT 포맷 | **미확정** — secret 환경변수 이름, 서명 알고리즘, claim 이름, metadata 스킴을 합의하지 않았다. chat 은 검증 로직을 한 파일에 몰아 두어 상수만 고치면 되게 해 두었다 |
| chat → api 토큰 전파 | **비활성** — 인터셉터가 주석 처리돼 있다 |
| api ↔ chat 커넥션 | **평문** — TLS 를 쓰지 않는다 |
| 장애 격리 | **부분적** — chat 은 api 커넥션 하나를 공유하고 재시도·서킷브레이커가 없다. 디바이스 조회만 3초 상한이 있고, 실패하면 발신자 스트림에만 전달한다 |
| 유저 캐시 재적재 | **api 쪽에서만** — chat 은 캐시에 쓰지 않고, api 의 `GetUsers` 가 조회 결과를 `user:{id}` 에 2분 TTL 로 적재한다 |
| `dm_store` | **미사용** — api 는 서버를 구현했지만 chat 은 클라이언트를 주입만 하고 부르지 않는다. 푸시 제목에 채널 이름을 못 쓰는 이유로 보인다 |
| 미리보기 부분 실패 구분 | **불가** — 누락과 빈 채널이 같은 모양으로 나간다 |
| 멤버십 캐시 무효화 | **api 적용 예정** — 그 전까지 최대 10분 지연 ([4절](#멤버십-변경-시-캐시-삭제-api-담당-적용-예정)) |
| 도메인 에러 코드 전달 | **없음** — chat 의 에러 코드를 gRPC status 로 옮기는 미들웨어가 통째로 주석 처리돼 있다 |
| `devices.device_id` UNIQUE | **없음** — 중복 행 → 죽은 토큰으로 푸시 |
| 기기 재로그인 시 `devices.user_id` 갱신 | **없음** — 이전 소유자의 채널 푸시가 지금 그 기기 사용자에게 간다 |
| 로그아웃 시 FCM 토큰 제거 | **없음** |
| 차단한 상대의 메시지 푸시 차단 | **없음** (`friends.status` 가 실효되지 않는다) |
| 채널 목록 참여자 조회 N+1 | 있음 → [dm-channel-model.md](../api/02-domain/dm-channel-model.md#6-채널-목록-조회) |
| api 의 chat 서버 주소 | 예제 설정(`application-example.yaml`)은 `static://localhost:8082`. 운영 값은 저장소에 없다 |

---

## 9. 함께 볼 문서

- [grpc-contract.md](grpc-contract.md) — proto 소유권과 인증 라우팅
- [proto-workflow.md](proto-workflow.md) — 이 계약(proto)을 바꾸는 절차
- [chat-message-delivery.md](../../architect/chat-message-delivery.md) — 앱이 chat 스트림을 여닫는 규칙
- [push-delivery.md](../chat/03-integration/push-delivery.md) — chat 이 `device_store` 응답을 어떻게 쓰나
- [dm-channel-model.md](../api/02-domain/dm-channel-model.md) — api 의 채널과 참여자
- [domain-glossary.md](../chat/01-foundation/domain-glossary.md) — `*_store` 이름 규칙과 방향
