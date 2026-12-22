# backend/chat

Go 채팅 서버. 메시지 송수신, 읽음 위치, 푸시(FCM)를 맡는다.
저장소 공통 규칙(브랜치, 커밋, 테스트, 시크릿)은 루트 `AGENTS.md` 를 따른다.

## 명령

이 디렉터리(`backend/chat`)에서 실행한다.

| 명령 | 용도 |
|---|---|
| `go build ./...` | 빌드 |
| `go test ./...` | 테스트 |
| `go vet ./...` | 정적 검사 |
| `../scripts/gen-proto.sh chat` | proto → `pkg/gen` 재생성 (`--check` 로 어긋남만 확인) |

`pkg/gen` 은 생성물이다. 직접 고치지 않는다. 절차는 [docs/backend/chat/04-conventions/proto-workflow.md](../../docs/backend/chat/04-conventions/proto-workflow.md).

---

# 아키텍처

## 레이어 구조

`Handler → UseCase → Repository`

- **Handler**: 외부 요청 수신, 입출력 변환, 유효성 검사
- **UseCase**: 비즈니스 로직, Repository 인터페이스에 의존
- **Repository**: DB, 캐시 등 외부 저장소 접근

## Middleware Context

auth middleware가 값을 보장하므로 Handler에서 error를 처리하지 않는다.

```go
user, _ := middleware.GetUser(ctx)
userID, _ := middleware.GetUserID(ctx)
deviceID, _ := middleware.GetDeviceID(ctx)
```

## 인터페이스 & Mocking

- 인터페이스는 구현체와 동일한 파일에 위치한다.
- mock은 [mockery](https://github.com/vektra/mockery)로 생성하며 대상 패키지의 `mocks/` 폴더에 위치한다.

```bash
mockery --name=<InterfaceName> --dir=<패키지 경로> --output=<패키지 경로>/mocks
```

---

# 테스트

테스트 코드는 대상 패키지의 `test/` 폴더에 작성한다.

```
internal/
  usecase/
    chat_usecase.go
    mocks/
    test/
      chat_usecase_test.go
  repository/
    chat_repository.go
    mocks/
    test/
      chat_repository_test.go
```

---

# 디렉토리 구조

- **internal/**: 비즈니스 로직, 서비스, 리포지토리 등 내부 코드
- **pkg/**: 외부 공개 가능한 유틸리티 및 범용 코드
