# 백엔드 개요

백엔드는 api, chat, signaling 서버 3개다. 이 문서는 서버마다 무엇을 책임지는지, 서로 무엇을 부르고 무엇을 함께 읽는지 정리한다.

---

## 1. 구성

```mermaid
flowchart TB
    App["앱"]

    subgraph BE["백엔드"]
        API["<b>api</b><br/>계정 · 관계 · 채널"]
        CHAT["<b>chat</b><br/>메시지 · 푸시"]
        RTC["<b>signaling</b><br/>음성·영상 통화 (SFU)"]
    end

    PG[("PostgreSQL")]
    CS[("Cassandra")]
    RD[("Redis")]
    R2[("Cloudflare R2")]
    FCM["FCM"]

    App -->|"external gRPC + 유저 JWT"| API
    App -->|"ChatService + 유저 JWT"| CHAT
    App -->|"SignalingService + 유저 JWT"| RTC

    CHAT -->|"user_store · device_store"| API
    CHAT -.->|"dm_store (호출부 없음)"| API
    RTC -->|"user_store"| API
    API -->|"chat_store"| CHAT

    API --- PG
    API --- RD
    API --- R2
    CHAT --- CS
    CHAT --- RD
    CHAT --- R2
    CHAT --> FCM
    RTC --- RD
```

앱은 **세 서버에 따로 붙는다.** api는 메시지 경로와 통화 경로에 끼어들지 않는다.

---

## 2. 책임 경계

| | api | chat | signaling |
| --- | --- | --- | --- |
| 언어 | Java 21 / Spring Boot | Go | Go |
| 담당 | 계정, 관계, 채널과 참여자 | 메시지, 읽은 위치, 실시간 전달, 푸시 | 통화 시그널링과 미디어 중계 |
| 저장소 | PostgreSQL, Redis, R2 | Cassandra, Redis, R2, FCM | 프로세스 메모리(통화 상태), Redis(presence) |

- **api**는 유저 계정과 프로필, OAuth 연동, JWT 발급, 친구, DM 채널과 참여자, 기기와 FCM 토큰, 프로필·채널 이미지를 가진다. 메시지 본문, 읽음 상태, 접속 여부, 통화 상태는 갖지 않는다.
- **chat**은 채널 안의 메시지와 첨부, 읽은 위치를 가진다. 유저, 채널 멤버십, 채널 이름은 갖지 않는다. 그래서 "이 유저가 이 채널에 속하는가"를 스스로 판단하지 못한다.
- **signaling**은 통화방의 연결과 트랙을 가진다. P2P가 아니라 SFU다.

chat을 api에서 뗀 이유는 채팅이 쓰기가 많고 지연에 민감해서다. 메시지는 Cassandra와 스트리밍으로 다루고, 관계형 데이터는 api의 RDB에 남겼다.

> 어느 서버 일인지 헷갈리면 "이 데이터가 없어지면 무엇이 깨지나"를 묻는다. 계정이 깨지면 api, 대화가 안 보이면 chat, 통화만 안 되면 signaling이다.

### 온라인 판정

온라인 여부는 chat이 전달 큐를 기준으로 판정한다. 정의와 끊김 감지는 [presence-and-streaming.md](../chat/presence-and-streaming.md)에 있다.

---

## 3. 호출 방향

| 호출 | 내용 | 자격 증명 |
| --- | --- | --- |
| 앱 → api · chat · signaling | `proto/danmalgi` (external) | 유저 JWT |
| chat → api | `user_store`, `device_store` (`dm_store`는 클라이언트만 있고 호출부 없음) | 실리지 않는다 |
| signaling → api | `user_store` | 실리지 않는다 |
| api → chat | `chat_store` | 앱이 보낸 유저 JWT를 그대로 전달 |

chat과 signaling은 유저 JWT를 직접 검증한다. 두 서버의 `JWT_SECRET`은 api의 `jwt.secret`과 같아야 한다.

chat과 signaling 사이에는 호출이 없다. 규칙과 빈틈은 [grpc-contract.md](grpc-contract.md)와 [api-chat.md](api-chat.md)에 있다.

---

## 4. 진실의 원천

| 데이터 | 원천 | 다른 서버가 얻는 방법 |
| --- | --- | --- |
| 유저 프로필 | api / PostgreSQL | Redis `user:{id}`, 없으면 `user_store.GetUsers` |
| 채널 참여자와 그 기기, FCM 토큰 | api / PostgreSQL | chat이 `device_store.GetChannelDevices` |
| 채널 이름 | api / PostgreSQL | `dm_store.GetChannelNames` (호출하는 서버가 없다) |
| 메시지 | chat / Cassandra | api가 `chat_store.GetLastMessages` |
| 읽은 위치, 안 읽은 수 | chat / Cassandra | 앱이 `MarkAsRead`로 기록, api가 `chat_store.GetUnreadCounts` |
| 통화 상태 | signaling / 프로세스 메모리 | 다른 서버는 읽지 않는다 |
| 통화 presence | signaling / Redis Hash `channel:{id}:voice` | 다른 서버는 읽지 않는다 |

---

## 5. 서버가 함께 쓰는 Redis 키

Redis는 서버마다 쓰는 캐시이면서 **서버 사이의 계약**이기도 하다. 아래 두 키는 한 서버의 사정만으로 바꿀 수 없다.

Go 서버는 `REDIS_HOST`와 `REDIS_PORT`만 읽는다. 비밀번호와 DB 번호를 지정하지 못한다. 그래서 세 서버가 같은 값을 보려면 Redis가 Go 서버에 비밀번호를 요구하지 않아야 하고, api도 DB 0을 써야 한다.

### `user:{id}`

api가 쓰고 chat과 signaling이 **직접 읽는다.** chat과 signaling은 이 키에 쓰지 않는다. TTL은 2분이다.

- 값은 `User` JSON이다. `profile_image_url`은 R2 key가 아니라 **조립된 public URL**이다. api는 캐시에 넣기 **전에** URL을 조립한다. 캐시 히트와 미스가 다른 값을 내면 다른 서버가 R2 key를 URL로 쓴다.
- 키 접두는 `user:`다. api의 `getUsers` 적재와 `uploadProfile` 삭제는 이 키를 직접 지정한다. `@Cacheable getUser`와 `@CachePut registerUser`의 접두는 `RedisConfig`의 `computePrefixWith`가 정한다.
- `computePrefixWith`를 지우면 뒤의 둘만 `user::{id}`를 쓴다.
  - chat과 signaling이 읽는 값은 틀리지 않는다. 미스가 나면 `GetUsers`를 부르고 api가 DB 값을 `user:{id}`에 채운다. 대신 `getUser`와 가입이 미리 채우던 만큼 히트가 줄고 `GetUsers` 호출이 는다. 에러가 없어서 발견이 늦다.
  - api에는 낡은 값이 남는다. `uploadProfile`이 `user::{id}`를 지우지 않으므로 `getUser`가 최대 2분 동안 이전 프로필을 돌려준다.
- **키 이름이나 값 모양을 바꾸면 세 서버를 함께 고친다.**

### `channel:{id}:all_users`

채널 멤버의 기기 목록이다. chat이 `GetChannelDevices` 응답을 10분 동안 캐시한다. 지금은 chat만 읽고 쓴다. 멤버가 바뀔 때 api가 이 키를 지우기로 했고, 아직 적용 전이다 ([api-chat.md](api-chat.md#멤버십-변경-시-캐시-삭제-api-담당-적용-예정)).

---

## 함께 볼 문서

- [grpc-contract.md](grpc-contract.md): proto 소유권과 인증 라우팅
- [api-chat.md](api-chat.md), [api-signaling.md](api-signaling.md): 서버 간 계약
- [api](../api/overview.md), [chat](../chat/overview.md), [signaling](../signaling/overview.md): 서버별 개요
