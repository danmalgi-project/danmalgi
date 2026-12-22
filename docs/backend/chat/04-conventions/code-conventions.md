# 코드 규약

레이어·테스트·mock 위치의 **정본은 [CLAUDE.md](../../../../backend/chat/CLAUDE.md)** 다.
여기에는 그 규약이 **왜 그런지**와, 지키지 않으면 무엇이 깨지는지를 적는다.

---

## 1. 레이어

`Handler → UseCase → Repository`. 핸들러는 입출력 변환만, usecase 가 규칙을, repository 가 저장소 접근을 맡는다.

구현할 때는 **의존 안쪽부터** 쌓는다 — `domain/repository → usecase → mapper → handler`.
요청이 흐르는 방향과 반대다. 바깥부터 쓰면 아직 없는 것을 부르게 된다.

> ⚠ 검증(validator) 레이어가 없다. 입력 검증을 둘 곳이 정해져 있지 않아 현재는 아무도 하지 않는
> 값들이 있다 (조회 `limit`, 채널 소속 여부). 새로 검증을 넣는다면 usecase 진입부가 가장 가깝다.

---

## 2. 인터페이스와 mock

- **인터페이스는 구현체와 같은 파일에 둔다.** 소비자 쪽에 두지 않는다.
  구현을 읽으면 계약이 바로 보이게 하려는 것이고, 파일 하나만 열면 되는 편이 낫다고 본 것이다.
- mock 은 mockery 가 대상 패키지의 `mocks/` 에 만든다. 대상 목록은 `.mockery.yaml` 에 있다.
- **mock 파일을 손으로 고치지 않는다.** 인터페이스를 바꿨으면 재생성한다. 손으로 고치면
  다음 재생성에서 사라지고, 그때는 컴파일이 깨져야 알 수 있다.

외부 SDK 를 직접 쓰지 않고 좁은 인터페이스로 감싸는 것도 같은 맥락이다 (FCM 발송, R2 업로드).
테스트에서 실제 서비스를 타지 않게 하려는 경계다.

---

## 3. 의존성 주입 (fx)

패키지마다 `module.go` 가 배선을 들고 있다. 구현체를 인터페이스로 승격할 때는 `fx.Annotate` + `fx.As` 를 쓴다.

> ⚠ **새 생성자를 만들고 `module.go` 에 등록하지 않으면 컴파일은 통과하고 기동 때 조립이 실패한다.**
> 빌드가 초록이어도 안심할 수 없는 유일한 부류다. 배선을 바꿨으면 실제로 한 번 띄워 봐야 한다
> (`go run ./cmd/...` 또는 Docker).

전달 큐(`MessageQueueManager`)는 **프로세스 전체에서 하나만** 있어야 해서 fx 싱글턴으로 주입한다
(`internal/manager/module.go`). chat usecase, presence usecase, 서버 종료 훅이 같은 인스턴스를 공유하므로
어느 한쪽에서 따로 만들면 전달과 접속 판정이 갈라진다.

---

## 4. 에러

- 저장소·usecase 는 `domain.CustomError` 로 감싸고 원인 에러에 스택을 붙인다.

  ```go
  // DirectMessageRepositoryImpl.Create
  return nil, domain.NewError(errors.WithStack(err), domain.PERSISTENCE_ERROR, "failed to create message")
  ```

- 입력 검증처럼 **gRPC 코드가 분명한 곳은 `status.Error*` 를 직접** 쓴다.

> ⚠ 도메인 에러 코드를 gRPC status 로 옮기는 미들웨어가 통째로 주석 처리돼 있다. 그래서 지금
> `CustomError.StatusCode` 는 클라이언트에 전달되지 않고 `Unknown` 으로 나간다. 코드를 새로 쓸 때
> "이 에러 코드가 클라이언트에 간다" 고 가정하면 안 된다 ([api-chat.md](../../architect/api-chat.md#8-알려진-빈틈)).
> 주석만 풀어서는 살아나지 않는다 — 주석 속 코드가 쓰는 `chatv1.ErrorCode`/`ErrorDetail` 이 proto 에 없어서 컴파일되지 않는다.
> 에러 코드를 proto 에 먼저 정해야 한다.

---

## 5. 컨텍스트 값

핸들러는 컨텍스트 헬퍼의 error 를 무시한다.

```go
// ChatHandler.SendMessage
user, _ := middleware.GetUser(ctx)
```

**인증 인터셉터가 값을 보장하기 때문**이며 CLAUDE.md 가 정한 규약이다. 뒤집어 말하면
**인증을 타지 않는 경로에서 이 헬퍼를 쓰면 zero value 를 조용히 쓰게 된다.** private 서비스
핸들러가 그런 경로다 — 서비스 JWT 경로에는 유저가 없다.

---

## 6. 테스트

- 테스트는 대상 패키지의 `test/` 폴더에 **소스 파일과 같은 이름**으로 둔다.
  패키지 이름은 `test` 라서 exported 만 부를 수 있다 — 의도적으로 블랙박스로 쓴다.
- 검증은 `go build ./...`, `go vet ./...`, `go test ./...` 로 돌린다 ([CLAUDE.md](../../../../backend/chat/CLAUDE.md)).

---

## 7. 이름과 타입 경계

- 유저 ID 는 경로에 따라 타입이 바뀐다 — Cassandra 는 `text`, proto 와 Redis 값은 숫자.
  **변환은 경계에서 한 번만** 하고, 그 결과를 도메인 타입으로 확정해 넘긴다.
- 캐시 키 같은 문자열 포맷은 **헬퍼 하나로 묶는다.** 유저 캐시 키가 그렇게 돼 있다.
  채널 키(`all_users`)는 아직 헬퍼 없이 문자열로 만든다 ([data-model.md](../01-foundation/data-model.md#5-알려진-빈틈)).
- 기존 오타 이름(`ChatUseaseImpl` 등)은 그대로 둔다. 이름만 고치는 변경은 리뷰 비용에 비해 얻는 게 없고,
  고칠 거면 한 번에 고친다.

---

## 8. 주석

문서와 같은 원칙이다 — **무엇을 하는지가 아니라 왜 그런지를 적는다.**

| 쓴다 | 안 쓴다 |
|---|---|
| 그 선택을 한 이유 (`// 논블로킹이라 느린 클라이언트가 전체를 막지 않는다`) | 코드를 그대로 옮긴 설명 |
| 지키지 않으면 깨지는 규약 (`// userMap 의 키는 캐시 키가 아니라 raw user ID 여야 한다`) | 함수 이름을 반복하는 주석 |
| 의도적으로 안 한 것 (`// 조회 실패해도 업데이트는 롤백하지 않는다`) | 주석 처리된 죽은 코드 |
| 다른 서버와의 계약 | |

- 확정되지 않은 것은 **확정되지 않았다고 적는다.** 서비스 JWT 검증부의 주석이 그 예다.
- 죽은 코드를 주석으로 남기지 않는다. 지금 리포에는 그런 블록이 남아 있는데(에러 미들웨어,
  로깅 인터셉터 초안) **새로 만들지 않는다.** 히스토리는 git 이 갖고 있다.

---

## 9. 알려진 빈틈

| 항목 | 현재 상태 |
|---|---|
| 검증 레이어 | **없음** — 레이어는 없고 일부 usecase(`MarkAsRead`, `chat_store`)가 입구에서 직접 검증한다. `limit`·채널 멤버십은 검증하지 않는다 |
| 배선 누락 검출 | **런타임에만** — `module.go` 등록을 빠뜨려도 빌드는 통과한다 |
| 에러 코드 전달 | **끊겨 있음** — 매핑 미들웨어가 주석 처리 |
| 주석 처리된 죽은 코드 | **남아 있음** — 에러 미들웨어, 로깅 인터셉터 초안, 토큰 전파 인터셉터 배선, keepalive 강제 정책(`server/grpc.go`), `token.Generate` |
| 린터 | **없음** — `golangci-lint` 설정이 없고, `go vet` 도 CI 에서 돌지 않는다 (손으로만 돌린다) |

---

## 10. 함께 볼 문서

- [CLAUDE.md](../../../../backend/chat/CLAUDE.md) — 레이어·테스트·mock 규약의 정본
- [proto-workflow.md](../../architect/proto-workflow.md) — 생성 코드를 다루는 법
