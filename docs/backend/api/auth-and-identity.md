# 인증과 신원

OAuth 로그인부터 회원가입 완료까지의 흐름과, 그 사이 `users` 행이 없는 상태를 어떻게 다루는지 정리한다.
JWT 검증과 인터셉터 판정 규칙도 여기 있다.

## 두 단계 가입

```mermaid
sequenceDiagram
    participant C as 클라이언트
    participant A as AuthService
    participant O as OAuth 제공자
    participant R as Redis
    participant D as PostgreSQL

    C->>A: Authorization(idToken, deviceId, oauthType)
    A->>O: idToken 검증
    O-->>A: sub, email

    alt 기존 유저
        A->>D: user_oauth_identities에서 (provider, sub) 조회
        A->>D: 신원 email / last_authenticated_at 갱신
        A-->>C: User(ACTIVE) + JWT{ userId, deviceId }
    else 신규
        A->>R: SET auth:pending:{sessionId}  (sessionId = UUID, users INSERT 없음)
        A-->>C: User(PENDING, id=0) + JWT{ pendingSessionId, deviceId }
        C->>A: Register(nickname, tag)   ← pending 토큰 사용
        A->>A: name·tag 길이 검사 (어기면 INVALID_ARGUMENT, 세션 유지)
        A->>D: INSERT users (ACTIVE) + user_oauth_identities (같은 트랜잭션)
        A->>R: 커밋 뒤: 완료 마커 기록, pending 키 삭제
        A-->>C: User(ACTIVE) + JWT{ userId, deviceId }   ← 새로 발급
    end
```

신규 가입자의 pending 토큰에는 `userId` 클레임이 없다. `Register`가 `users` 행을 만든 뒤에야 `userId`가 있는 토큰이 발급된다.
클라이언트는 `RegisterResponse.access_token`으로 가지고 있던 pending 토큰을 반드시 바꿔야 한다. pending 토큰으로는 `Register` 이후의 다른 RPC를 부를 수 없다([인터셉터 판정](#인터셉터-판정)).

### `users` 행을 미리 만들지 않는 이유

`Authorization` 때 행을 먼저 넣으면, 닉네임 입력 화면에서 이탈한 사람의 행이 `uk_users_name_tag`를 계속 점유한다.
그래서 가입이 끝날 때까지는 Redis에 pending 세션만 두고, `users`에 들어가는 행은 처음부터 `ACTIVE`다.

### pending 세션을 UUID로 식별하는 이유

`users.id`는 `IDENTITY`라 INSERT 전에는 없다. 세션은 `AuthService.authorize`가 `UUID.randomUUID()`로 발급한 값으로 식별한다.
재로그인마다 새 UUID가 나가므로 동시 로그인 경합이나 식별자 재사용 문제가 생기지 않는다. 이 구조를 미리 뽑은 `users.id`로 되돌리면 그 경합과 `save()`가 남의 행을 UPDATE로 덮는 문제가 다시 생긴다.

대가로 `Register` 응답이 유일하게 진짜 토큰을 주는 지점이 된다. 응답이 유실될 때를 대비해 완료 마커로 재시도를 멱등하게 만든다([Register의 멱등성](#register의-멱등성)).

## pending 세션

`PendingAuthStore`가 Redis에 두 키를 쓴다. TTL은 둘 다 30분이고, 그 이유는 `PendingAuthStore.PENDING_TTL` Javadoc에 있다. 키 목록은 [overview.md](overview.md#redis-키)에 있다.

- `auth:pending:{sessionId}`는 `PendingOAuthProfile` 본체다. `Register`가 읽는다.
- `auth:registered:{sessionId}`는 `Register` 완료 마커이고 값은 생성된 userId다.
- 버려진 세션은 TTL로 사라진다. 재로그인은 새 세션을 만든다.
- Apple 신규 유저는 refresh token을 `CredentialCipher` 암호문으로 pending 프로필에 담아 두고, `Register` 트랜잭션에서 `user_oauth_credentials`에 저장한다.
- `PendingOAuthProfile.profileImageUrl`은 지금 어떤 어댑터도 채우지 않는다. 항상 null이다.

## 인터셉터 판정

`GrpcAuthInterceptor`는 토큰 클레임 종류로 먼저 가른다. `userId` 클레임이 있으면 등록 완료 토큰이고, 없으면(`pendingSessionId`) pending 토큰이다.

- 등록 완료 토큰은 `UserService.getUser`로 유저를 찾는다. 이 조회는 `user:{id}` 캐시를 탄다. 행이 없으면 `UNAUTHENTICATED`다. 이 경로는 Redis의 pending 키를 보지 않는다.
- pending 토큰은 허용 목록 밖 RPC면 Redis를 보지 않고 바로 `FAILED_PRECONDITION`으로 거부한다. 허용 목록 안이면 pending 세션이나 완료 마커 중 하나가 있어야 통과하고, 둘 다 없으면 `UNAUTHENTICATED`다. 이 경로는 DB를 보지 않는다.
- 서명·파싱 실패, 두 클레임이 모두 없음, `deviceId` 클레임 없음은 모두 `UNAUTHENTICATED "invalid jwt token"`이다.

인터셉터의 실패는 status를 직접 닫는다. status와 클라이언트 대응은 [error-catalog.md](error-catalog.md#인증-실패)에 있다.

pending 토큰이 부를 수 있는 RPC는 회원가입 화면이 자기완결적으로 동작할 최소 집합이다(`GrpcAuthInterceptor.PENDING_ALLOWED_METHODS`).

| RPC | pending 토큰 |
| --- | --- |
| `AuthService/Authorization` | 인증을 건너뛴다 (토큰 없는 진입점) |
| `AuthService/Register` | 허용 |
| `UserService/VerifyNameAndTag` | 허용 |
| 그 외 | `FAILED_PRECONDITION` |

### Context로 흐르는 값

인터셉터가 검증 뒤 `GrpcContext`에 값을 심는다. 구현체는 호출자의 id를 여기서 꺼낸다. 요청 필드로 받지 않는 이유는 [`../architect/grpc-contract.md`](../architect/grpc-contract.md)에 있다.

| 키 | 출처 | 등록 완료 토큰 | pending 토큰 |
| --- | --- | --- | --- |
| `USER_ID` | `userId` 클레임 | 있음 | 없음 |
| `PENDING_SESSION_ID` | `pendingSessionId` 클레임 | 없음 | 있음 |
| `DEVICE_ID` | `deviceId` 클레임 | 있음 | 있음 |
| `JWT_TOKEN` | 원본 Bearer 토큰 | 있음 | 없음 |
| `USER` | `UserService.getUser` | 있음 | 없음 |

`JWT_TOKEN`은 chat 호출에 클라이언트 토큰을 그대로 실어 보내는 데 쓴다(`JwtForwardingClientInterceptor`). pending 토큰을 심지 않는 것은 의도다. 허용된 두 RPC는 chat을 부르지 않으므로 필요가 없고, 심지 않으면 pending 토큰이 다운스트림으로 새는 경로가 없다.

## JWT

`JwtTokenProvider`가 `jwt.secret`으로 HS256 서명한다. 토큰은 두 종류이고 한 토큰에 `userId`와 `pendingSessionId`가 함께 들어가지 않는다.
`deviceId`는 두 토큰 모두 필수 클레임이다.

> ⚠ 만료가 없다. `generateToken`과 `generatePendingToken` 모두 `exp`를 넣지 않고, 검증은 `exp`가 있을 때만 본다. 리프레시 체계도 없다. pending 세션은 Redis TTL로 끊기지만, 완료 마커가 남은 30분 동안은 같은 pending 토큰으로 `Register`를 다시 불러 진짜 토큰을 받을 수 있다. 같은 토큰을 signaling도 검증하므로 만료 도입은 서버 사이 변경이다 → [`../architect/api-signaling.md`](../architect/api-signaling.md)

> ⚠ `jwt.secret`이 32바이트 미만이어도 기동은 된다. 길이 검사는 발급과 검증 때만 한다. 그때 `Authorization`의 토큰 발급은 `FAILED_PRECONDITION`을 낸다. 인터셉터는 `IllegalStateException`도 잡아 `UNAUTHENTICATED "invalid jwt token"`으로 닫으므로, 토큰이 필요한 모든 호출이 클라이언트에게 재로그인 신호가 된다.

## OAuth 제공자

`OAuthPlatformAuthorizationPort` 구현체(`GoogleOAuthAuthorizationAdapter`, `AppleOAuthAuthorizationAdapter`)를 `OauthType`별로 라우팅한다.
새 제공자는 `OauthType`에 추가하고 포트 구현체를 빈으로 등록하면 배선된다. 같은 타입의 포트가 둘이면 `AuthService` 생성자가 기동을 막는다.

- 계정은 `users`가 아니라 OAuth 신원(`provider`, `sub`)으로 찾는다. email은 식별에 쓰지 않는다.
- 도메인 `OauthType`에는 번호가 없다. DB와 pending 키에는 이름으로 저장하고, proto와는 `AuthGrpcMapper.toDomainOauthType`의 switch로 변환한다.
- `User`(proto, 캐시, `user_store`)에는 OAuth 제공자가 실리지 않는다. 한 유저가 여러 제공자를 가질 수 있어서다. proto `User.oauth_type = 5`는 `reserved`다.
- ⚠ 연동·해제 RPC가 없다. `uk_user_oauth_identities_user_provider`는 그때를 위한 제약이다.

### idToken 검증

Apple과 Google은 같은 규칙으로 검증한다. 규칙과 각 항목의 이유는 `OidcIdTokenVerifier` Javadoc과 주석에 있다. 서명은 RS256만, `aud`는 정확히 1개, `exp`·`iat` 필수다.

- `aud` 허용 목록은 `oauth.apple.audiences`, `oauth.google.audiences`다. 둘 다 기본값이 없어 비어 있으면 기동하지 않는다.
- 서명 알고리즘을 RS256 하나로 고정했다. 제공자가 서명 알고리즘을 바꾸면 그 제공자 로그인이 전부 막힌다. 그때 verifier에 알고리즘을 추가한다.
- Google은 `azp`를 읽지 않는다. 네이티브 앱은 `aud`에 서버(웹) client ID가 오는 구성이 흔하므로, `oauth.google.audiences`에 넣을 값은 실제 토큰을 디코드해 확인한다. 틀리면 Google 로그인이 전부 막힌다.
- JWKS 조회 실패는 `OauthProviderUnavailableException`(`UNAVAILABLE`)이다. 토큰이 틀린 것이 아니므로 클라이언트는 재로그인이 아니라 재시도한다.

> ⚠ Google은 nonce를 소비하지 않는다. 유출된 id_token을 `exp` 창 안에서 재사용할 수 있고, 우리 JWT에 만료가 없어 그 한 번이 영구 세션이 된다.

> ⚠ 검증이 없던 시절에 위조 토큰으로 만들어진 Google 계정이 있다면 그대로 남는다. 탐지·정리는 하지 않았다.

### Apple nonce

앱이 `raw_nonce`를 만들어 Apple에는 `sha256(raw_nonce)`의 소문자 hex를, 서버에는 원문을 보낸다. 어댑터가 둘을 비교하고 통과한 nonce를 Redis `auth:oauth:used-nonce:*`에 1회용으로 소비한다.
기존 유저는 idToken만으로 로그인되고 우리 JWT는 만료가 없으므로, 재사용을 막지 않으면 새어 나간 (idToken, `raw_nonce`) 쌍이 영구 세션이 된다.

- 소비는 어댑터의 다른 검사가 모두 끝난 뒤에 한다. 그래서 서비스 단계(code 교환 등)에서 실패한 요청을 같은 idToken으로 다시 보내면 nonce 재사용으로 거절된다. `UNAVAILABLE`을 받은 Apple 로그인은 Apple 인증부터 다시 해야 한다.
- `raw_nonce` 없이 nonce 클레임이 있는 토큰은 거절한다.

> ⚠ 구 앱 토큰(nonce 클레임도 `raw_nonce`도 없음)은 `oauth.apple.nonce-required=false`인 동안 통과하고 재사용을 막지 못한다. `accepted without nonce` info 로그로 비율을 보고, 구 앱이 빠지면 플래그를 켠다.

### Apple authorization code 교환

계정 삭제 때 Apple revoke를 하려면 refresh token이 필요하고, 그 토큰은 로그인 때 받은 `authorization_code`를 교환해야만 얻는다. code는 5분 안에 한 번만 쓸 수 있어 `Register`로 미룰 수 없으므로 `Authorization`에서 교환한다.

- 교환(`OAuthAuthorizationCodeExchangePort`)은 idToken 검증과 분리했다. 실패했을 때 막을지가 기존 유저인지에 달려 있고, 그 판단은 DB를 보는 `AuthService`가 한다. Google은 교환 구현이 없어 교환하지 않는다.
- `client_id`는 검증된 idToken의 `aud`다. iOS는 Bundle ID, Android는 Services ID가 된다. Services ID로 받은 code는 `redirect_uri`를 함께 보내야 교환된다.
- 응답 id_token의 `sub`가 로그인 idToken의 `sub`와 같은지 확인한다(`SUBJECT_MISMATCH`).

| 상황 | 결과 |
| --- | --- |
| 신규 유저, 교환 성공 | 암호문을 pending 프로필에 담고 `Register`에서 저장 |
| 신규 유저, 교환 실패 또는 code 없음 | 로그인 실패. 토큰 없이 가입하면 revoke할 수 없다. pending 세션을 만들기 전에 막는다 |
| 기존 유저, 교환 성공 | `user_oauth_credentials`를 신원 id 기준으로 upsert |
| 기존 유저, 교환 실패 또는 code 없음 | 경고 로그만 남기고 로그인 허용. 다음 성공 때 채워진다 |
| 신규·기존 모두, code가 다른 계정의 것 | 로그인 실패 (`UNAUTHENTICATED`) |

실패 status는 `AuthorizationCodeExchangeException.Reason`이 정한다.

> ⚠ pending TTL 안에 다시 로그인하면 새 refresh token이 pending을 덮어쓴다. 이전 토큰은 Apple 쪽에서 revoke되지 않은 채 남는다.

> ⚠ 기존 유저가 교환에 계속 실패하면 저장된 토큰이 오래된 채로 남는다. 주기적 유효성 검사는 없다.

### Apple 주소를 설정으로 바꿀 수 없는 이유

Apple JWKS URI(`AppleIdTokenVerifier.JWK_SET_URI`)와 토큰 URI(`AppleAuthorizationCodeExchangeAdapter.TOKEN_URI`)는 상수다. JWKS URI는 Apple idToken 신뢰의 기점이라, 설정 한 줄로 옮길 수 있으면 설정 실수나 설정값 탈취만으로 아무 서명 토큰이나 통과한다. 그래서 로컬에서 가짜 Apple 서버로 돌리는 우회로는 `@Profile("local")` 빈이 나가는 요청의 호스트를 바꾸는 방식으로만 두었다(`AppleLocalHostRewriteRequestFactory`). 운영 프로필에는 그 빈을 만드는 경로가 없다. 실행 방법은 [`backend/api/README.md`](../../../backend/api/README.md)에 있다.

> ⚠ `local` 프로필이 운영에서 켜지면 Apple 신뢰 기점이 통째로 가짜 서버로 넘어간다. 방어는 기동 때 남기는 WARN 로그 하나다.

## UserStatus

- `PENDING`은 더 이상 생기지 않는다. `UserEntity.registerNew`는 항상 `ACTIVE`로 만든다.
- `BLOCKED`와 `WITHDRAWAL`로 바꾸는 코드는 없다.
- 그래서 `verifyNameAndTag`, `findByNameAndTag`, `user_store.GetUsers`에는 status 필터가 없다. 탈퇴·정지를 구현하면 이 조회들에 필터를 함께 넣어야 한다. 예외는 `UserService.searchUser`(SearchUser RPC)다. 친구 후보를 보여주는 조회라 `ACTIVE`만 돌려준다.

## Register의 멱등성

응답 유실 뒤의 재시도는 현실적인 시나리오다. pending 토큰에는 만료가 없어 클라이언트가 같은 토큰으로 몇 번이든 다시 부를 수 있다. `AuthService.registerUser`는 이렇게 동작한다.

- 먼저 name·tag를 `User.validateNameAndTag`로 검사한다(trim 뒤 16자·5자). 어기면 Redis·DB를 건드리지 않고 `UserValidateException`(`INVALID_ARGUMENT`)이다. pending 세션이 남아 같은 토큰으로 바로 다시 부를 수 있다.
- 완료 마커가 있으면 그 userId의 유저를 그대로 돌려준다. pending 세션보다 먼저 본다.
- pending 세션이 있으면 가입한다. 트랜잭션이 커밋된 뒤(`afterCommit`) 완료 마커를 남기고 pending 키를 지운다.
- 둘 다 없으면 `PendingRegistrationNotFoundException`(`UNAUTHENTICATED`)이다. 복구 경로는 `Authorization` 재호출뿐이다.
- `PENDING_SESSION_ID`가 없으면(등록 완료 토큰으로 부름) `AlreadyRegisteredException`(`ALREADY_EXISTS`)이다. 정상 클라이언트에서는 생기지 않는다.

토큰 재발급은 `registerUser` 밖에서 한다. `AuthGrpc.register`가 `registerUser`를 부른 뒤 `issueAccessToken`을 따로 부른다. 토큰까지 담은 DTO를 반환하면 `@CachePut(key = "#result.id")`의 SpEL이 DTO 구조를 타야 해서, 깨져도 런타임에만 드러난다.

> ⚠ 다른 닉네임으로 다시 불러도 개명되지 않는다. 완료 마커 경로는 기존 유저를 그대로 돌려준다.

Redis 쓰기를 커밋 뒤로 미루는 이유는 Redis가 트랜잭션에 묶이지 않아서다. 커밋 전에 pending 키를 지우면 롤백이나 커밋 실패 때 세션만 사라지고 완료 마커는 없는 유저를 가리켜, 사용자가 처음부터 다시 로그인해야 했다([이슈 #13](https://github.com/danmalgi-project/danmalgi/issues/13): 컬럼 길이가 도메인 상한보다 커서 긴 name이 INSERT 뒤에야 걸리던 문제). 길이 검사를 맨 앞으로 옮긴 것도 같은 이유다. `VerifyNameAndTag`도 같은 규칙으로 거절한다.

완료 마커를 pending 삭제보다 먼저 쓰고, 조회도 마커를 먼저 본다. 두 쓰기 사이에 실패해 둘 다 남아도 재시도가 멱등 성공한다.

> ⚠ 커밋은 됐는데 완료 마커 기록이 실패하면(Redis 장애) 클라이언트는 에러를 받고, 재시도는 남은 pending 세션으로 가입을 다시 시도해 중복 확인에서 `DuplicatedUserException`이 난다. 복구 경로는 `Authorization` 재호출이다. 신원 행이 있으므로 기존 유저로 로그인된다.

## 함께 볼 문서

- [overview.md](overview.md) — `users`·`user_oauth_identities`·`devices` 함정, Redis 키
- [error-catalog.md](error-catalog.md) — 인증 실패 status와 클라이언트 분기
- [`../architect/grpc-contract.md`](../architect/grpc-contract.md) — external/internal 라우팅, 인증을 건너뛰는 RPC
- [`../architect/api-signaling.md`](../architect/api-signaling.md) — signaling과 JWT를 함께 쓰는 문제
