# backend/chat

Go 채팅 서버. 메시지 송수신, 읽은 위치, 푸시(FCM)를 맡는다.
저장소 공통 규칙(브랜치, 커밋, 테스트, 시크릿)은 루트 `AGENTS.md`를 따른다. 설계와 동작은 [docs/backend/chat](../../docs/backend/chat/README.md)에 있다.

## 명령

이 디렉터리(`backend/chat`)에서 실행한다. webp 라이브러리 때문에 cgo(C 컴파일러)가 필요하다.

| 명령 | 용도 |
| --- | --- |
| `go build ./...` | 빌드 |
| `go test ./...` | 테스트 |
| `go vet ./...` | 정적 검사 |
| `mockery` | `.mockery.yaml`(v3 설정)에 적힌 mock 재생성 |
| `../scripts/gen-proto.sh chat` | proto → `pkg/gen` 재생성 (`--check`로 어긋남만 확인) |

`pkg/gen`은 생성물이다. 직접 고치지 않는다. 절차는 [proto-workflow.md](../../docs/backend/architect/proto-workflow.md).

CI가 돌지 않으므로 위 명령을 직접 돌린다 ([이유](../../docs/backend/chat/overview.md#6-검사와-mock)).

## 레이어

`Handler → UseCase → Repository`. 구현은 `domain/repository → usecase → mapper → handler` 순서로 한다.

- Handler는 입출력 변환만 한다. 검증과 규칙은 usecase에 둔다.
- Repository는 DB, 캐시 같은 외부 저장소 접근만 한다.
- 파일을 밖으로 내려주는 경로는 `resolveFileURL`을 거친다. 빠뜨리면 클라이언트가 URL 대신 R2 key를 받는다.

## 인증 컨텍스트

```go
user, _ := middleware.GetUser(ctx)
userID, _ := middleware.GetUserID(ctx)
deviceID, _ := middleware.GetDeviceID(ctx)
```

- 유저 경로의 핸들러는 error를 처리하지 않는다. 인증 인터셉터가 값을 보장한다.
- private(`chat_store`) 핸들러에서는 쓰지 않는다. 서비스 JWT 경로에는 유저가 없어 `nil`이나 zero value가 온다.
- private 서비스를 추가하면 `auth_dispatch.go`의 분기 조건도 고친다.

## 인터페이스와 mock

- 인터페이스는 구현체와 같은 파일에 둔다. 구현을 읽을 때 계약이 바로 보이게 한다.
- FCM, R2 같은 외부 SDK는 좁은 인터페이스로 감싼다.
- mock은 대상 패키지의 `mocks/`에 둔다. 손으로 고치지 않고 `mockery`로 재생성한다. 새 대상은 `.mockery.yaml`에 추가한다.
- mockery 버전은 저장소에 고정돼 있지 않다. 재생성한 뒤 diff를 확인한다.

`.mockery.yaml`에 없는 mock의 인터페이스를 바꾸면 `.mockery.yaml`에 먼저 추가한다 ([대상](../../docs/backend/chat/overview.md#6-검사와-mock)).

## 의존성 주입 (fx)

- 새 생성자는 패키지의 `module.go`에 등록한다. 빠뜨려도 빌드는 통과하고 **기동할 때만** 실패한다. 배선을 바꾸면 서버를 띄워 확인한다.
- `MessageQueueManager`는 fx 싱글턴 하나만 쓴다. 따로 만들면 전달과 접속 판정이 갈라진다.

## 에러

- repository와 usecase는 `domain.NewError(errors.WithStack(err), 코드, 메시지)`로 감싼다.
- gRPC 코드가 분명한 입력 검증은 `status.Error*`를 직접 쓴다.
- **`CustomError`의 코드는 클라이언트에 가지 않는다.** `Unknown`으로 나간다. 매핑 미들웨어가 주석 처리돼 있다. 주석만 풀면 `chatv1.ErrorCode`, `ErrorDetail`이 proto에 없어 컴파일되지 않는다.

## 데이터와 이름

- 유저 ID의 타입(Cassandra `text`, proto·JWT 숫자)은 경계에서 한 번만 바꾼다.
- 유저 캐시 키는 `userCacheKey` 헬퍼로만 만든다. `domain.User`의 json 태그는 api가 쓰는 `user:{id}` 값과 맞아야 한다.
- 스키마를 바꾸면 `erd.cql`을 고치고 환경마다 직접 적용한다.
- `ChatUseaseImpl` 같은 기존 오타 이름은 유지한다.

## 주석

왜 그런지를 적는다. 코드를 말로 옮기지 않는다. 확정되지 않은 것은 확정되지 않았다고 적는다. 죽은 코드를 주석으로 남기지 않는다.

## 테스트

대상 패키지의 `test/` 폴더에 소스 파일과 같은 이름으로 둔다. 패키지 이름은 `test`라서 exported만 부를 수 있다. 블랙박스로 쓴다.

```
internal/
  usecase/
    chat_usecase.go
    mocks/
    test/
      chat_usecase_test.go
  repository/
    direct_message_repository.go
    mocks/
    test/
      direct_message_repository_test.go
```
