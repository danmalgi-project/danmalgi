# backend 계약

backend 와는 **양방향**이다. 이 서버가 부르는 API 가 셋, backend 가 부르는 API 가 하나.
이름이 다 `*_store` 라서 방향을 헷갈리기 쉽다.

---

## 1. 큰 그림

```mermaid
flowchart LR
    Chat["chat-server"]
    Backend["backend"]

    Chat -- "user_store.v1 / GetUsers" --> Backend
    Chat -- "device_store.v1 / GetChannelDevices" --> Backend
    Chat -. "dm_store.v1 / GetChannelNames<br/>(호출부 없음)" .-> Backend
    Backend -- "chat_store.v1 / GetLastMessages<br/>GetUnreadCounts" --> Chat
```

| 서비스 | 구현자 | 호출자 | 쓰이는 곳 |
|---|---|---|---|
| `user_store.v1` | backend | chat-server | 메시지 작성자 정보, 인증 시 유저 조회 |
| `device_store.v1` | backend | chat-server | 푸시 대상 디바이스 |
| `dm_store.v1` | backend | chat-server | **없음** (클라이언트만 배선) |
| `chat_store.v1` | **chat-server** | backend | 채널 목록의 마지막 메시지, 안 읽은 메시지 수 |

`chat_store` 만 이쪽이 서버다. 그래서 인증도 반대 방향으로 동작한다 (→ [3절](#3-인증-경계)).

---

## 2. 무엇을 받아오나

**유저** — 메시지를 돌려줄 때 작성자 정보가 필요하고, 인증 단계에서도 유저를 조회한다.
Redis `user:<id>` 캐시를 먼저 보고 없는 것만 backend 에 묻는다. 여러 건은 한 번에 묶어서 묻는다.

> ⚠ 캐시를 **읽기만 한다.** backend 응답을 캐시에 다시 넣지 않으므로, 캐시가 비어 있으면
> 모든 요청이 backend 왕복으로 이어진다. 캐시를 채우는 주체가 backend 라는 전제에 의존한다.

**디바이스** — 채널에 속한 디바이스와 FCM 토큰. Redis `channel:<id>:all_users` 에 10분 TTL 로 캐시한다.
이 목록이 **스트림 전달 대상과 FCM 후보를 모두 정한다** — presence 는 후보를 줄이기만 한다
([push-delivery.md](push-delivery.md#2-대상은-캐시에서-온다)).

### 멤버십 변경 시 캐시 삭제 (backend 담당, 적용 예정)

채널 멤버가 바뀌면 **backend 가 `channel:<id>:all_users` 를 지운다(DEL).** 다음 메시지에서 캐시 미스가 나고
이 서버가 `GetChannelDevices` 로 최신 목록을 다시 받아 캐시한다. 이 서버는 바꿀 것이 없다.

| 시점 | 지우지 않으면 (TTL 10분 만료까지) |
|---|---|
| 채널 나가기 (`LeaveDirectMessageChannel`) | 나간 유저에게 그 채널의 새 메시지가 **스트림과 FCM 으로 계속 간다** (본문 노출) |
| 기존 채널에 멤버 추가 | 들어온 유저가 스트림도 FCM 도 **받지 못한다** |
| 채널 생성 | 해당 없음 — 보통 캐시가 아직 없다 |

> 기기 등록·해제나 FCM 토큰 변경도 같은 캐시에 들어 있으므로, 그때도 그 유저가 속한 채널의 키를
> 지우면 반영이 빨라진다. 이것은 필수는 아니다.

적용되기 전까지는 위 표의 지연이 남는다. 클라이언트는 방에 들어갈 때 `GetPreviousMessages` 로 보완하고
나간 방의 이벤트는 무시한다 ([client-stream-guide.md](client-stream-guide.md)).

### 왜 유저를 미리 모아서 묻나

메시지 목록을 그리려면 작성자 정보가 필요한데, 한 화면에 같은 사람이 여러 번 나온다.
작성자별로 따로 물으면 N+1 이 되므로 **등장한 유저 ID 를 모아 한 번에** 조회한다.
반환 맵의 키는 캐시 키가 아니라 **원본 유저 ID 문자열**이다 — 이 규약을 깨면 조회 측에서
조용히 nil 작성자가 섞인다.

---

## 3. 인증 경계

들어오는 호출은 **메서드 이름으로 갈라서** 다르게 검증한다.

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
- 사용자 경로는 토큰의 `userId` 와 `deviceId` claim 을 **둘 다** 요구한다. `deviceId` 는
  전달 큐의 키(`userID → deviceID`)라서 도메인상 필수다.

> ⚠ 서비스 JWT 의 와이어 포맷(secret 환경변수 이름, 서명 알고리즘, claim 이름, metadata 스킴)이
> backend 와 **확정되지 않았다.** 그래서 검증 로직을 한 파일에 몰아두고 상수만 고치면 되게 해 두었다.
> backend 가 다른 형식으로 보내기 시작하면 private API 전체가 `UNAUTHENTICATED` 로 막힌다.

새 private 서비스를 추가할 때는 **분기 조건도 같이 고쳐야 한다.** 빠뜨리면 backend 호출이
사용자 JWT 경로로 가서 인증에 실패한다.

---

## 4. 토큰 전파

나가는 호출에 사용자 토큰을 실어 **사용자 권한으로 대리 호출**하는 것이 설계 의도다.
인터셉터도 있고 테스트도 있다.

> ⚠ 그런데 **인터셉터가 커넥션 생성 코드에서 주석 처리돼 있다.**
>
> ```go
> // NewApiClient
> grpc.NewClient(url,
>     grpc.WithTransportCredentials(insecure.NewCredentials()),
>     // grpc.WithChainUnaryInterceptor(UnaryTokenForwardInterceptor),
>     // grpc.WithChainStreamInterceptor(StreamTokenForwardInterceptor),
> )
> ```

결과적으로 backend 호출에는 토큰이 실리지 않는다.

| 경로 | 토큰 | 어떻게 |
|---|---|---|
| 모든 호출 (`GetChannelDevices`, `GetUsers` 등) | **안 실린다** | 인터셉터가 꺼져 있고, 들어온 metadata 는 자동 전파되지 않는다 |

`GetChannelDevices` 는 예전에 푸시 고루틴 안에서 불려 아래 헬퍼의 토큰이 실렸지만, 지금은 메시지 전달 직전의
동기 경로(요청 컨텍스트)에서 불려 토큰이 실리지 않는다. FCM 발송만 여전히 헬퍼 컨텍스트로 돈다.

backend 가 `*_store` API 에 인증을 요구하기 시작하면 **유저 조회부터 깨진다.**
지금 동작하는 이유는 그쪽이 아직 열려 있기 때문이다.

### 왜 푸시만 별도 헬퍼를 쓰나

푸시는 요청 응답 뒤에 고루틴으로 돌기 때문에, 요청 컨텍스트를 그대로 쓰면 응답과 동시에 취소된다.
그래서 **토큰만 떼어 새 background 컨텍스트**에 붙인다. 대신 그 컨텍스트에는 데드라인이 없다.

---

## 5. 채널 미리보기 계약

backend 가 채팅 목록을 그릴 때 부르는 `chat_store.v1/GetLastMessages` 의 규칙이다.

- 채널 ID 목록을 받아 채널마다 최신 1건을 돌려준다. 요청 상한 500개, 내부 병렬 16.
- **부분 실패를 감춘다.** 개별 채널의 조회 에러·빈 채널·작성자 ID 파싱 실패는 로그만 남기고
  그 채널을 응답에서 뺀다. 전체 RPC 는 성공한다.
- 본문 없이 첨부만 있는 메시지의 `content` 는 `"file"` **토큰**으로 대체한다. 이미지·동영상·파일을
  구분하지 않는다 — 저장된 key 만으로는 원래 타입을 신뢰할 수 없어서다.
  사용자에게 보일 실제 문구는 **backend 가 정한다.**
- 응답 순서는 요청 순서와 무관하다.

### 왜 부분 실패를 감추나

채팅 목록은 한 채널이 실패했다고 화면 전체가 비면 안 되는 종류다. 그래서 되는 만큼 돌려준다.

> ⚠ 대신 **"메시지가 없는 채널" 과 "이번에 못 가져온 채널" 을 호출측이 구분할 수 없다.**
> backend 는 둘 다 빈 미리보기로 그리게 되고, Cassandra 가 불안정하면 멀쩡한 대화가 빈 방으로 보인다.

---

## 6. 안 읽은 메시지 수 계약

backend 가 채팅 목록의 `DirectMessageChannelListItem.unread_count` 를 채울 때 부르는
`chat_store.v1/GetUnreadCounts` 의 규칙이다. 읽은 위치는 이 서버가 저장한다
(클라이언트가 `chat.v1/MarkAsRead` 로 갱신, [data-model.md](../01-foundation/data-model.md#읽은-위치--channel_read_cursors)).

- 요청은 `user_id` 와 채널 목록. 채널마다 `joined_at` 을 선택으로 받는다. 상한 500개, 내부 병렬 16.
- 채널마다 `id > max(읽은 위치, joined_at 하한)` 인 메시지를 **본인 메시지 제외**하고 센다.
  읽은 위치도 `joined_at` 도 없으면 채널 처음부터 센다.
- `count` 는 최대 100. 100 이면 99 를 넘었다는 뜻이고 클라이언트는 "99+" 로 그린다.
  상한에 닿으면 멈추므로 안 읽은 메시지가 많아도 비용이 늘지 않는다.
- `GetLastMessages` 처럼 **개별 채널 실패는 응답에서 뺀다.** backend 는 빠진 채널을 0 으로 다룬다.
  단, 읽은 위치 조회(유저 파티션 1회)가 실패하면 RPC 전체가 실패한다.
- 응답 순서는 요청 순서와 무관하다.

### joined_at 은 멤버십의 가입 시각이다

`users.created_at`(계정 생성 시각)이 아니라 **해당 채널 멤버십 행이 생긴 시각**을 보낸다.
이 값이 있어야 대화 중인 방에 새로 들어온 유저가 가입 전 메시지까지 안 읽음으로 보지 않고,
나갔다 다시 들어온 유저의 예전 읽은 위치가 무시된다.

> ⚠ 지금은 기존 방에 멤버를 추가하는 RPC 가 없어서 모든 멤버가 빈 방에서 시작한다.
> 그래서 `joined_at` 을 보내지 않아도 결과가 같다. 초대 기능이 생기면 반드시 보내야 한다.

---

## 7. 알려진 빈틈

| 항목 | 현재 상태 |
|---|---|
| 토큰 전파 | **비활성** — 인터셉터가 주석 처리돼 있다. 푸시 경로만 토큰을 싣는다 |
| backend 커넥션 | **평문** — TLS 를 쓰지 않는다 |
| 서비스 JWT 포맷 | **미확정** — backend 와 합의되면 상수 조정 필요 |
| 유저 캐시 재적재 | **없음** — backend 응답을 캐시에 넣지 않는다 |
| `dm_store` | **미사용** — 클라이언트만 배선돼 있다. 푸시 제목에 채널 이름을 못 쓰는 이유로 보인다 |
| 부분 실패 구분 | **불가** — 누락과 빈 채널이 같은 모양으로 나간다 |
| 도메인 에러 코드 전달 | **없음** — 에러 코드를 gRPC status 로 옮기는 미들웨어가 통째로 주석 처리돼 있다. 클라이언트는 실패 종류를 구분할 수 없다 |
| 장애 격리 | **없음** — backend 커넥션 하나를 공유한다. 재시도·서킷브레이커 없이 gRPC 기본 동작에 의존한다 |

---

## 8. 함께 볼 문서

- [push-delivery.md](push-delivery.md) — `device_store` 응답을 어떻게 쓰나
- [proto-workflow.md](../04-conventions/proto-workflow.md) — 이 계약(proto)을 바꾸는 절차
- [domain-glossary.md](../01-foundation/domain-glossary.md) — `*_store` 이름 규칙과 방향
