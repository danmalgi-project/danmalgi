# 에러 카탈로그

예외가 어떤 경로로 gRPC status가 되는지, 그 매핑이 만드는 함정, 클라이언트가 무엇으로 분기해도 되는지 정리한다.
예외별 status는 코드가 정본이다. 도메인 예외는 `GrpcException.getStatus()`로, 표준 예외는 `GlobalGrpcExceptionHandler`의 switch로 스스로 선언한다.

## 두 갈래 경로

```mermaid
flowchart TB
    E["예외 발생"] --> W{"어디서 터졌나?"}
    W -->|"인터셉터"| I["serverCall.close(...)<br/><b>핸들러를 타지 않는다</b>"]
    W -->|"service / validator"| G["GlobalGrpcExceptionHandler"]
    G --> S{"GrpcException 구현?"}
    S -->|"예"| D["선언된 Status + toDescription()"]
    S -->|"아니오"| F["표준 예외 → switch 매핑, 그 외 INTERNAL"]
```

인터셉터에서 던진 예외는 `GlobalGrpcExceptionHandler`를 타지 않는다. 그래서 `GrpcAuthInterceptor`는 `serverCall.close(Status..., new Metadata())`로 직접 닫는다.
인터셉터에 새 실패 경로를 `throw`로 쓰면 의도한 status가 아니라 `UNKNOWN`이 나간다.

## 이 매핑이 만드는 함정

- `DataIntegrityViolationException` → `ALREADY_EXISTS`는 UNIQUE 위반을 가정한다. FK 위반, NOT NULL 위반, 컬럼 길이 초과도 같은 예외라 "이미 존재한다"는 틀린 응답이 나간다.
- Register에서 `uk_user_oauth_identities_provider_subject` 위반도 `ALREADY_EXISTS`로 나간다. 같은 제공자 계정이 다른 기기에서 먼저 가입을 끝낸 좁은 경합이다. 앱은 "다른 값 입력"으로 처리하지만 닉네임을 바꿔도 계속 실패한다. 다시 `Authorization`하면 기존 유저로 로그인되어 풀린다. 창이 좁고 재로그인으로 풀리므로 전용 예외를 두지 않았다.
- `IllegalStateException` → `FAILED_PRECONDITION`이라 서버 설정 오류가 클라이언트 잘못처럼 보인다. 짧은 `jwt.secret`이 그 예다 ([auth-and-identity.md](auth-and-identity.md#jwt)).
- `NoSuchElementException` → `NOT_FOUND` 덕에 `UserDirectMessageChannelService.getUserChannel`은 전용 예외 없이 올바른 status를 낸다. 전용 예외로 바꾸기 전에 [dm-channel.md](dm-channel.md#나가기)의 남의 방을 숨기는 규칙을 본다.
- `FriendshipService`는 도메인 예외 없이 `IllegalArgumentException`을 던진다. 남의 friendshipId면 `INVALID_ARGUMENT`가 나가는데 의미로는 `NOT_FOUND`다.
- `AuthorizationCodeExchangeException`은 `Reason`에 따라 `UNAUTHENTICATED`·`UNAVAILABLE`·`INTERNAL`로 갈린다. 서버 설정 오류(`FAILED`)를 `INTERNAL`로 감싸 `FAILED_PRECONDITION`으로 새지 않게 한다.

> ⚠ 에러 코드 체계(`google.rpc.ErrorInfo` 등)가 없다. 클라이언트가 받는 것은 status와 description 문자열뿐이다.

## description에 내부 정보가 그대로 나간다

`GlobalGrpcExceptionHandler.messageOrDefault`는 예외 메시지를 그대로 description에 싣는다. 기본 문구는 메시지가 비었을 때만 쓴다.
`default -> INTERNAL` 가지도 같아서, 잡히지 않은 예외의 원문(SQL 오류, 내부 메시지 등)이 앱까지 나갈 수 있다.

도메인 예외의 메시지에도 식별자가 들어 있다.

```
"receiver user not found: name=홍길동, tag=1234"
"user direct message channel not found: userId=42, channelId=7"
```

디버깅에는 좋지만 존재 여부를 탐침당할 수 있다.

> ⚠ 운영 전에 손봐야 한다. 최소한 `INTERNAL` 가지는 원문을 로그에만 남기고 응답은 고정 문구로 나눈다.

## 인증 실패

`GrpcAuthInterceptor`가 직접 닫는 status다. 판정 순서는 [auth-and-identity.md](auth-and-identity.md#인터셉터-판정)에 있다.

| 조건 | Status | 앱의 대응 |
| --- | --- | --- |
| `Authorization` 헤더나 토큰이 없거나 틀림, 토큰의 유저나 pending 세션이 없음 | `UNAUTHENTICATED` | 재로그인 |
| pending 토큰으로 허용 목록 밖 RPC | `FAILED_PRECONDITION` | 닉네임 입력 화면 |

`FAILED_PRECONDITION`은 다른 뜻으로도 나온다. 앱은 description에 `registration is not completed`가 있는지로 pending을 가른다. 두 대응이 다르므로 status만으로 뭉뚱그리지 않는다.

## 클라이언트가 기대해도 되는 status

| Status | 뜻 | 앱의 대응 |
| --- | --- | --- |
| `UNAUTHENTICATED` | 토큰 문제, OAuth 토큰 검증 실패 | 재로그인 |
| `UNAVAILABLE` | OAuth 제공자 장애, Apple code 교환 장애 | 재시도. Apple 로그인은 Apple 인증부터 다시 ([auth-and-identity.md](auth-and-identity.md#apple-nonce)) |
| `FAILED_PRECONDITION` | 상태가 맞지 않음 | 화면 전환 또는 안내 |
| `INVALID_ARGUMENT` | 입력 형식 오류 | 입력 수정 유도 |
| `ALREADY_EXISTS` | 중복 (주로 name+tag) | 다른 값 입력 유도 |
| `NOT_FOUND` | 대상 없음 | 목록 갱신 |
| `PERMISSION_DENIED` | 내 것이 아님 | 목록 갱신 |
| `UNIMPLEMENTED` | 미지원 | 앱 업데이트 안내 |
| `RESOURCE_EXHAUSTED` | 이미지가 gRPC 수신 한도(4MB) 초과 | 작은 이미지로 다시 ([media-storage.md](media-storage.md#입력-검증)) |
| `INTERNAL` | 서버 오류 | 재시도 |

description 문자열로 분기하지 않는다. 예외로 허용하는 것은 위 pending 판별 하나뿐이고, 이것도 전용 status나 error detail로 옮기는 편이 낫다.

## 사용처 없는 예외

`AuthUserNotFoundException`(`NOT_FOUND`)과 `InvalidRelationStatusException`(`INVALID_ARGUMENT`)은 던지는 코드가 없다. 지우거나 원래 의도한 자리에 넣는다.
`InvalidRelationStatusException`은 Relation 상태값 검증 자리로 보인다 → [relationship.md](relationship.md#relation-상태-전이)

## 함께 볼 문서

- [auth-and-identity.md](auth-and-identity.md) — pending 허용 목록과 인터셉터 판정
- [`backend/api/AGENTS.md`](../../../backend/api/AGENTS.md) — validator와 도메인 예외 작성 규칙
