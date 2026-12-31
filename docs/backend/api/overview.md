# api 개요

api 서버가 무엇을 소유하는지, 헷갈리기 쉬운 이름, 데이터가 어디에 있고 무엇이 지워지지 않는지를 정리한다.
서버 3개의 구성과 서로 기대는 것은 [`../architect/overview.md`](../architect/overview.md)에 있다.

## 책임

api가 가진 것은 계정이 깨지면 같이 깨지는 데이터다.

- 유저 계정과 프로필, OAuth 신원, JWT 발급
- 친구 요청(`Relation`)과 친구 관계(`Friendship`)
- 채널의 존재와 참여자(`direct_message_channels`, `user_direct_message_channels`)
- 기기와 FCM 토큰 등록
- 프로필·채널 이미지 업로드(R2)

api가 가지지 않는 것도 있다.

- 메시지 본문과 읽음 상태. 채널 목록의 마지막 메시지와 안 읽은 수도 chat에 물어본다 → [dm-channel.md](dm-channel.md#채널-목록-조회)
- 접속 여부(온라인/오프라인). chat이 판정한다. api 코드에 "온라인" 개념이 없는 것이 정상이다.
- 통화 세션 상태. signaling 소관이다.

## 헷갈리는 이름

### `Relation`과 `Friendship`

둘은 별개 테이블이고 생명주기도 다르다.

| | `Relation` | `Friendship` |
| --- | --- | --- |
| 테이블 | `relations` | `friends` |
| 뜻 | 친구 요청 (아직 친구 아님) | 성립된 친구 관계 |
| 행 | `requester` → `receiver` 단방향 1행 | `user` → `friend` 양방향 2행 |
| 만드는 곳 | `AddRelationship` | `Relation`이 `ACCEPT` 될 때 자동으로 2행 |
| proto | `proto/danmalgi/relationship/v1` | `proto/danmalgi/friend/v1` |

같은 것을 패키지는 `relation`, proto는 `relationship`, 엔티티는 `RelationEntity`로 부른다. 전이 규칙은 [relationship.md](relationship.md)에 있다.

### DMC와 UDMC

| | DMC (`direct_message_channels`) | UDMC (`user_direct_message_channels`) |
| --- | --- | --- |
| 뜻 | 방 그 자체 | 누가 어느 방에 있는가 + 그 사람에게 보이는 방 이름 |
| 값 | 모든 참여자가 같은 값을 본다 (`isGroup`, 채널 이미지) | 사람마다 다르다 (`channelName`, `joinedAt`) |

참여자도 방 이름도 DMC에 없다. 약어 `udmc`는 패키지 이름이라 검색 키워드로 쓸 수 있다. 자세한 것은 [dm-channel.md](dm-channel.md)에 있다.

### external과 internal

| | external | internal |
| --- | --- | --- |
| proto 경로 | `proto/danmalgi/<이름>/v1` | `backend/proto/danmalgi/<이름>_store/v1` |
| 호출자 | 앱 | chat, signaling |
| 인증 | 유저 JWT (`GrpcAuthInterceptor`) | `GrpcInternalAuthInterceptor` |

이 두 이름은 proto `package`가 아니라 `java_package`의 구분이다. internal을 판별하는 방법과 internal 무인증 빈틈은 [`../architect/grpc-contract.md`](../architect/grpc-contract.md)에 있다.

`*_store`는 다른 서버가 api 데이터를 읽어 가는 조회 전용 어댑터다. `store/` 패키지는 기존 도메인 서비스를 감싸기만 한다. `chat_store`만 방향이 반대다. api가 chat을 부를 때 쓰는 클라이언트 쪽 proto다.

### 이미지 컬럼값과 응답 URL

`users.profile_image_url`, `direct_message_channels.channel_image_url`에는 URL이 아니라 R2 object key가 들어간다. 이름이 `_url`이라 오해하기 쉽다. 응답을 만들 때 URL로 조립하고, 프로필과 채널이 조립 방식이 다르다 → [media-storage.md](media-storage.md#url-발급)

### pending 프로필

`PendingOAuthProfile`은 OAuth 인증은 끝났지만 아직 `users` 행이 없는 사람이다. Redis에만 있다 → [auth-and-identity.md](auth-and-identity.md#pending-세션)

## 데이터 지도

컬럼 정의는 JPA 엔티티가 정본이다. 아래는 관계와 함정만 적는다.

```mermaid
erDiagram
    users ||--o{ devices : "소유 (device_id UNIQUE 없음)"
    users ||--|{ user_oauth_identities : "로그인 수단"
    user_oauth_identities ||--o| user_oauth_credentials : "refresh token을 받은 신원만"
    users ||--o{ relations : "requester / receiver"
    users ||--o{ friends : "user / friend (한 관계에 2행)"
    users ||--o{ user_direct_message_channels : "참여"
    direct_message_channels ||--o{ user_direct_message_channels : "참여자"
```

- 채널 참여자 집합의 유일성(1:1 방 중복 금지)은 제약이 아니라 advisory lock이 지킨다 → [dm-channel.md](dm-channel.md#11-중복-방지)
- `direct_message_channels.id`는 chat의 Cassandra 파티션 키로도 쓰인다. 두 저장소를 잇는 유일한 값이다.

## 테이블별 함정

### `users`

- `users.id`는 `@GeneratedValue(IDENTITY)`다. INSERT 때 DB가 채운다. 가입이 끝나기 전 상태는 `users` 행이 아니라 Redis의 UUID 세션으로 표현한다 → [auth-and-identity.md](auth-and-identity.md#두-단계-가입)
- 새로 생기는 행은 모두 `status = ACTIVE`다. 상태 전환 빈틈은 [auth-and-identity.md](auth-and-identity.md#userstatus)에 있다.
- OAuth 제공자 정보는 여기 없다. `user_oauth_identities`에 있다. `users.email`은 가입에 쓴 제공자가 준 값을 복사한 대표 이메일이고, 이후 로그인에서 바꾸지 않는다.
- 필드 이름과 컬럼 이름이 다른 곳은 `name` → `nickname` 하나다.
- `uk_users_name_tag (nickname, tag)`는 친구 추가의 전제다. 친구 추가는 id가 아니라 name+tag로 사람을 찾는다.

name과 tag의 상한은 두 곳에 있다.

| | 도메인 검증 (`User.validate`) | 컬럼 |
| --- | --- | --- |
| name (`nickname`) | 16자, 공백만은 불가 | `varchar(32)` |
| tag | 5자, 공백만은 불가 | `varchar(16)` |

실제 제약은 도메인 검증이다. 상한을 바꿀 때는 두 곳을 같이 본다.

> ⚠ Register는 도메인 검증을 INSERT 뒤에 탄다. 상한을 넘는 이름으로 Register를 부르면 pending 세션이 소모된다 → [auth-and-identity.md](auth-and-identity.md#register의-멱등성)

### `user_oauth_identities`

- 로그인 수단 하나가 1행이다. 로그인 조회 키는 `(provider, provider_subject)`다.
- `users`와 1:N인 것은 나중에 Google과 Apple을 함께 연동하기 위해서다. 지금은 가입 때 하나만 생기고 연동·해제 RPC는 없다.
- `provider`는 `@Enumerated(STRING)`, 즉 이름으로 저장한다. 상수 이름을 바꾸면 기존 행이 깨진다.
- (확인 필요) Hibernate가 `@Enumerated(STRING)` 컬럼에 CHECK 제약을 만든다면, 제공자를 추가할 때 수동 DDL이 필요하다.

### `user_oauth_credentials`

- OAuth refresh token 암호문이다. 계정 삭제·연동 해제 때 제공자 revoke에 쓴다.
- 키는 `users.id`가 아니라 신원 id다. 쓰기는 `UserOAuthCredentialJpaRepository.upsert`(`INSERT … ON CONFLICT`)로만 한다.
- ⚠ 계정 삭제 기능이 없어 이 행을 지우는 코드도 없다.

### `devices`

한 유저의 기기 한 대가 1행이고 FCM 토큰의 소유 단위다. `deviceId`는 클라이언트가 만든 값이고 JWT 클레임에 들어간다.
등록은 `AuthService/UpsertFcmToken`(`AuthService.upsertFcmToken`) 하나다.

- `deviceId`는 요청 필드가 아니라 JWT 클레임에서 온다.
- pending 토큰으로는 부를 수 없다. `devices.user_id` FK 때문에 유저 행 없이는 저장할 수 없다.
- 같은 `deviceId` 행이 있으면 FCM 토큰만 바꾸고, 없으면 새 행을 만든다. 그 뒤 Redis `device:{deviceId}`에 요청한 userId로 값을 쓴다.

> ⚠ `device_id`에 UNIQUE 제약이 없다. `findFirstByDeviceId`의 `First`가 그 흔적이다. 같은 `deviceId` 행이 여럿이면 갱신되지 않는 행이 남고, 그 행의 죽은 FCM 토큰으로 푸시가 나간다.

> ⚠ `updateUserIdAndFcmToken`은 이름과 달리 `user`를 바꾸지 않는다. 한 기기에서 다른 계정으로 로그인해도 `devices.user_id`는 이전 소유자를 가리킨다. 그러면 이전 소유자의 채널 푸시가 지금 그 기기를 쓰는 사람에게 간다. 같은 호출이 Redis `device:{deviceId}`에는 새 userId를 쓰므로 Redis와 DB가 서로 다른 소유자를 가리킨다.

> ⚠ 로그아웃 RPC가 없어 FCM 토큰을 지우는 경로가 없다.

### `relations`와 `friends`

행 규칙(한 관계에 몇 행인지, soft delete, UNIQUE 제약이 없는 것)은 [relationship.md](relationship.md#두-테이블의-관계)에 있다.

### `direct_message_channels`와 `user_direct_message_channels`

- `UNIQUE (user_id, direct_message_channel_id)`가 있다.
- `channel_name`은 참여자마다 다르고 32자 제한이 있다.
- `joined_at`은 nullable이다. 이유와 쓰임은 [dm-channel.md](dm-channel.md#joined_at)에 있다.
- 나가기가 무엇을 지우는지는 [dm-channel.md](dm-channel.md#나가기)가 정본이다.

## Redis 키

api가 쓰는 키만 적는다. chat이 쓰는 키와 서버 사이에 공유하는 키의 계약은 [`../architect/overview.md`](../architect/overview.md)에 있다.

| 키 | TTL | 쓰는 곳 | 읽는 곳 |
| --- | --- | --- | --- |
| `user:{id}` | 2분 | 캐시 매니저(`UserService.getUser`의 `@Cacheable`, `AuthService.registerUser`의 `@CachePut`), `UserService.getUsers`(`multiSet` 후 2분 `expire`). `UserService.uploadProfile`이 지운다 | api, chat, signaling |
| `device:{deviceId}` | 10분 (캐시 기본값) | `DeviceService.putDevice`의 `@CachePut` | 없음 |
| `auth:pending:{sessionId}` | 30분 | `PendingAuthStore` | api 인터셉터, `registerUser` |
| `auth:registered:{sessionId}` | 30분 | `PendingAuthStore` (Register 완료 마커) | api 인터셉터, `registerUser` |
| `auth:oauth:used-nonce:{oauthType}:{nonce}` | 토큰 `exp` + 60초 | `OAuthNonceReplayStore` (`SETNX`) | 같은 곳 |

- `device:{deviceId}`는 쓰기만 하고 아무도 읽지 않는다. chat과 signaling 코드에 이 키를 읽는 곳이 없고, api에도 `@Cacheable("device")`가 없다. 지우거나 형식을 바꿔도 다른 서버는 깨지지 않는다.
- `user:{id}`는 서버 간 계약이다. 값 모양, URL을 조립하는 시점, 키 접두(`computePrefixWith`)는 [`../architect/overview.md`](../architect/overview.md)에 있다.
- 값은 `GenericJacksonJsonRedisSerializer` + default typing으로 직렬화한다. 그래서 Redis에 들어가는 도메인 객체(`PendingOAuthProfile` 등)에는 기본 생성자와 setter가 필요하다.

## 저장소 경계

| 저장소 | api가 두는 것 |
| --- | --- |
| PostgreSQL | 위 데이터 지도의 테이블 전부 |
| Redis | 위 키 |
| R2 | `profiles/{userId}/{UUID}.webp`, `channels/{channelId}/{UUID}.webp` |

메시지 본문은 chat의 Cassandra에 있다. api는 Cassandra에 접근하지 않는다.

### 지워지지 않는 것

| 대상 | 상태 |
| --- | --- |
| 이전 프로필·채널 이미지 | R2에 계속 쌓인다. R2 삭제 API를 부르는 코드가 없다 |
| 삭제된 채널의 메시지 | Cassandra에 남는다. chat에 메시지 삭제 RPC가 없다 |
| 나가기가 빈 채널을 지우게 되기 전에 생긴 참여자 0명 채널 | `direct_message_channels`에 남아 있다 |
| `status=DELETE` 친구 | `friends` 행이 남는다 |
| 끝난 요청 | `relations`에 `ACCEPT`·`REJECT`·`CANCEL`로 남는다 |
| OAuth refresh token | 계정 삭제 기능이 없어 남는다 |

채널을 지우면 chat 쪽 메시지는 고아가 된다. 1:1 방은 나가는 순간, 그룹 방은 마지막 멤버가 나갈 때 채널이 지워지므로 실제로 생기는 일이다.

## `ddl-auto: update`의 한계

스키마는 `ddl-auto: update`로 운영한다. 엔티티가 스키마를 만들고, 마이그레이션 도구는 없다.
컬럼과 테이블 추가는 자동으로 반영된다. 컬럼 삭제, 타입·길이 변경, 리네임, 제약 추가·삭제, 기존 데이터 정리는 반영되지 않는다.

그래서 이 문서가 "없다"고 적은 UNIQUE 제약과 인덱스는 엔티티에 애너테이션을 붙여도 운영 DB에 생기지 않는다. DDL을 직접 실행해야 하고, 중복 데이터가 이미 있으면 제약 생성이 실패한다. 행이 있는 테이블에 NOT NULL 컬럼도 추가하지 못한다.

> ⚠ `@UniqueConstraint` 외에 명시적 인덱스가 없다. PostgreSQL은 FK 컬럼에 인덱스를 자동으로 만들지 않으므로 `relations`·`friends`·`user_direct_message_channels`·`devices`의 FK·`device_id` 조회가 순차 스캔이 될 수 있다.

## 함께 볼 문서

- [`../architect/overview.md`](../architect/overview.md) — 서버 3개의 책임, 진실의 원천, 공유 Redis 키
- [auth-and-identity.md](auth-and-identity.md) — UUID pending 세션, JWT, 인터셉터
- [dm-channel.md](dm-channel.md) — DMC/UDMC, 나가기, 채널 목록
- [media-storage.md](media-storage.md) — R2 key와 URL 발급
