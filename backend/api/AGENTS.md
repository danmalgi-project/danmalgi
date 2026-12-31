# backend/api

Spring Boot 4 + Spring gRPC 서버. Java 21 / PostgreSQL / Redis / Cloudflare R2.
저장소 공통 규칙(브랜치, 커밋, 테스트, 시크릿)은 루트 `AGENTS.md`를 따른다.
이 파일에는 명령, 손대면 안 되는 것, 코드 규칙만 짧게 둔다. 설계와 이유는 `docs/backend/api/`에 있다.

## 먼저 읽을 것

| 상황 | 문서 |
| --- | --- |
| 처음 만짐 | [docs/backend/api/README.md](../../docs/backend/api/README.md) — 읽는 순서와 빈틈 색인 |
| 용어·데이터 위치 | [docs/backend/api/overview.md](../../docs/backend/api/overview.md) |
| RPC 추가·수정 | [docs/backend/architect/grpc-contract.md](../../docs/backend/architect/grpc-contract.md) |
| 예외를 던질 때 | [docs/backend/api/error-catalog.md](../../docs/backend/api/error-catalog.md) |

## 명령

이 디렉터리(`backend/api`)에서 실행한다.

| 명령 | 용도 |
| --- | --- |
| `./gradlew test` | 기본 검증. proto 생성 → 컴파일 → 단위 테스트 |
| `./gradlew clean build -x test` | clean build |
| `./gradlew test --tests '<패턴>'` | 일부 테스트만 |
| `./gradlew bootRun` | 로컬 기동 (`application.yaml` 필요, [README.md](README.md#설정)) |
| `docker build -f backend/api/Dockerfile .` | Docker 이미지 (저장소 루트에서 실행) |

proto는 Gradle이 빌드 때 루트의 `proto/danmalgi`, `backend/proto/danmalgi`에서 직접 생성한다.

⚠ `jacoco` 플러그인은 선언돼 있지만 `test`에 연결돼 있지 않다. `./gradlew test`는 커버리지 리포트를 만들지 않는다.

## 손대면 안 되는 것

- proto. 정본은 루트의 `proto/danmalgi`와 `backend/proto/danmalgi`다. 다른 서버·클라이언트와의 계약이므로 스키마 변경이 필요하면 구현을 멈추고 사용자에게 알린다.
- `build/generated/**`. proto 생성 코드다.
- `src/main/resources/application.yaml`. `.gitignore` 대상이고 평문 시크릿이 들어 있다. 커밋하지 않는다. 새 설정은 `application-example.yaml`에 키 이름만 추가한다.

## 코드 규칙

### 패키지와 레이어

- 도메인으로 먼저 자르고 그 안을 레이어로 자른다: `grpc/`(`mapper/`, `validator/`), `service/`, `domain/`(`model/`, `exception/`), `repository/`(`entity/`, `persistence/`), `infrastructure/`.
- 독립된 테이블과 독립된 불변식이 있으면 도메인을 나눈다. `udmc`가 `dm`에서 나뉜 것이 그 예다.
- `store/`는 internal proto 어댑터라 `grpc/`만 둔다. 자체 service·domain 없이 기존 도메인 서비스를 감싼다.
- `chat/`은 서버가 아니라 chat을 부르는 클라이언트다(`client/{mapper,interceptor,config}`).
- 요청 흐름은 gRPC 핸들러 → validator → service → mapper다. 구현도 이 순서로 한다.
- proto 타입과 `StreamObserver`는 `grpc/` 밖으로 내지 않는다. service 시그니처에 `XxxProto`가 보이면 경계가 샌 것이다.
- `domain/model`은 Spring·JPA·proto·infrastructure를 import하지 않는다.
  - ⚠ 지금 `user/domain/model/User.java`와 `dm/domain/model/DirectMessage.java`가 `R2Uploader`를 import한다. 새 코드에서 따라 하지 않는다.
- 패키지 순환을 만들지 않는다. 예: `UserEntity.registerNew`는 `user/repository` → `auth/domain` 의존을 피하려고 `PendingOAuthProfile` 대신 원시 타입을 받는다.
- 호출자 id를 요청 메시지 필드로 받지 않는다. `GrpcContext.USER_ID`에서 꺼낸다.

### 엔티티

- `@Setter`를 쓰지 않는다. 변경은 의도가 드러나는 `updateXxx()`로 한다.
- 생성은 정적 팩토리(`of`, `from`, `registerNew`, `link`)로 한다.
- 기본 생성자는 `@NoArgsConstructor(access = PROTECTED)`로 둔다. `DeviceEntity`와 `UserDirectMessageChannelEntity`는 지금 public이다. 새 엔티티는 따라 하지 않는다.
- proto와 번호로 맞추는 enum(`UserStatus`, `RelationStatus`, `FriendStatus`)은 `int` 컬럼에 number로 저장한다. 이름으로 저장하는 enum(`OauthType` → `user_oauth_identities.provider`)은 `@Enumerated(STRING)`이고 상수 이름을 바꾸지 않는다.
- Redis에 넣는 도메인 객체(`PendingOAuthProfile` 등)에는 기본 생성자와 setter를 둔다. 직렬화가 default typing이라 필요하다.
- `@Data`를 쓰지 않는다.

### enum 매핑

- proto enum과 도메인 enum은 number로 맞춘다. 값을 추가할 때 양쪽을 같이 고친다. 어긋나면 조용히 오염된다.
- `OauthType`은 번호가 없다. `AuthGrpcMapper.toDomainOauthType`의 switch로 이름을 매핑한다.
- `forNumber()` 결과가 `UNRECOGNIZED`일 수 있다. validator에서 `INVALID_ARGUMENT`로 막는다.

### validator

- `@Component` 빈으로 두고 `IllegalArgumentException`만 던진다. 전부 `INVALID_ARGUMENT`가 된다.
- 형식만 본다: blank, 양수, `UNRECOGNIZED`, 크기, 확장자, 중복 원소. proto3는 unset과 기본값을 구분하지 않으므로 그 경계를 validator가 만든다.
- 존재·권한은 service가 도메인 예외로 처리한다.
- 메시지는 영문 소문자로 쓴다. 필드 이름 표기는 지금 camelCase(`relationshipId`)와 proto 표기(`friend_ids`)가 섞여 있다. 같은 validator 안에서는 기존 표기를 따른다.

### mapper와 예외

- mapper는 static 메서드만 두고 빈으로 등록하지 않는다. 이름은 `toProtoXxx` / `toDomainXxx`.
- 도메인 예외는 `RuntimeException`을 상속하고 `GrpcException`을 구현해 status를 스스로 선언한다. checked 예외를 쓰지 않는다.
- 예외 메시지는 description으로 클라이언트에 그대로 나간다. 내부 정보를 넣기 전에 [error-catalog.md](../../docs/backend/api/error-catalog.md#description에-내부-정보가-그대로-나간다)를 본다.
- 인터셉터의 실패는 `throw`하지 않고 `serverCall.close(...)`로 닫는다. 인터셉터 예외는 `GlobalGrpcExceptionHandler`를 타지 않는다.

### 주석

- 한글로 쓴다(Javadoc 포함). 무엇이 아니라 왜를 쓴다. 기각한 대안과 미완성 상태를 남긴다.
- 메서드 하나에만 해당하는 이유는 문서가 아니라 주석에 쓴다.

### 테스트

- 메서드 하나당 테스트 클래스 하나. 소스와 같은 패키지에 `<Class><Method>Test`로 둔다(예: `DirectMessageServiceLeaveChannelTest`). mapper·validator는 접두어 없는 `<Method>Test`도 쓴다.
- 테스트 메서드 이름은 한글로 `{메서드}_{상황}_{기대}`. `@DisplayName`을 쓰지 않는다.
- 단언은 AssertJ만 쓴다. 테스트 클래스는 package-private이다. fixture는 `{도메인}/fixture/XxxFixture.java`의 static 팩토리로 둔다.
- 제약을 고정하는 테스트(`ParticipantsLockKeyOfTest`, `GrpcServiceInterceptorFilterTest`, `RedisConfigRedisCacheManagerTest`, `R2UploaderToPublicUrlTest`)가 깨지면 테스트를 고치기 전에 왜 바뀌는지 판단한다.

## 문서 유지

동작을 바꾸는 변경은 `docs/backend/api/`의 해당 절을 같이 고친다. 새 문서는 `docs/backend/api/README.md` 목록에 한 줄을 추가한다.
