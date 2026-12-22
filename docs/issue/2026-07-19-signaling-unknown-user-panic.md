# 존재하지 않는 userId 로 signaling 서버가 패닉하는 문제

signaling 이 api 의 `user_store.GetUsers` 응답을 비어 있는지 확인하지 않고 인덱싱한다.
조회한 유저가 없으면 **index out of range 패닉**으로 프로세스가 죽을 수 있다.

| 항목 | 내용 |
|---|---|
| 발견 | 2026-07-19 (`tools/webrtc-adapter` 연결별 토큰 작업 리뷰) |
| 상태 | **미해결** — 방어 코드 없음 |
| 위치 | `backend/signaling/internal/usecase/service/user_service.go` — `proto := response.Users[0]` |
| 같은 코드 | `backend/chat/internal/usecase/user_usecase.go` — chat 도 같은 방식으로 인덱싱한다 |

---

## 1. 증상

`GetUserByID` 가 Redis 캐시 미스 시 api 의 `user_store.GetUsers` 를 호출하고,
응답의 `response.Users[0]` 을 무조건 인덱싱한다. 조회한 userId 가 실존하지 않아 `Users` 가 비면 패닉한다.

패닉에 닿는 호출 경로:

- `AuthMiddleware` (`internal/server/middleware/auth_middleware.go`) — 모든 signaling 연결이 토큰의 userId 로 `GetUserByID` 를 거친다.
- `OnTrack` 이벤트 (`internal/signaling/event.go`) — 트랙 수신 시에도 `context.Background()` 로 호출한다.

**두 경로 모두 프로세스를 죽인다.** recovery 인터셉터는 있지만 `AuthDispatch*Interceptor` **뒤에** 체인돼 있어
(`internal/server/grpc.go`) 인증 단계의 패닉을 잡지 못한다. `OnTrack` 은 pion 의 goroutine 에서 돌아 인터셉터 범위 밖이다.

## 2. 지금 패닉이 나지 않는 이유

api 의 `GetUsers` 는 부분 응답을 돌려주지 않는다. 요청한 id 중 하나라도 없으면 통째로 `NOT_FOUND` 로 실패하고,
signaling 은 `err != nil` 로 걸러낸다 ([api-signaling.md](../backend/architect/api-signaling.md#4-user_storegetusers-의-동작이-signaling-안정성에-직결된다)).

즉 **api 의 응답 형태에 기대어 우연히 막혀 있다.** api 가 "없는 id 는 빼고 반환" 으로 바꾸는 순간 패닉이 난다.

## 3. 위험이 커진 이유

`tools/webrtc-adapter` 가 **웹에서 받은 임의 userId 로 JWT 를 즉석 서명**해 서버로 보낸다.
서명은 유효하므로 `token.Validate` 는 통과하고, 실존하지 않는 userId 가 곧장 `GetUserByID` 까지 도달한다.
잘못된 userId 입력만으로 패닉을 유발할 수 있는 표면이 생겼다.

지금 `run.sh`/`run.ps1` 의 기본값(standalone)은 가짜 `GetUsers` 가 어떤 id 든 유저를 돌려줘서(`internal/client/fake.go`)
응답이 비지 않는다. 실제 api 에 붙이는 `-WithBackend` 에서도 api 가 `NOT_FOUND` 에러를 주므로 막혀 있다. 방어 코드가 없는 것은 그대로다.

## 4. 해결 방향

1. `user_service.go` 에서 `len(response.Users) == 0` 을 먼저 검사해 도메인 에러(예: `ErrUserNotFound`)를 반환하고,
   `AuthMiddleware` 가 이를 `codes.Unauthenticated` 또는 `NotFound` 로 매핑한다.
2. recovery 인터셉터를 인증 인터셉터보다 **앞에** 체인한다. `OnTrack` 경로는 goroutine 안에서 직접 recover 하거나 에러로 처리한다.
3. 회귀 테스트: 빈 `Users` 응답에 대해 패닉 대신 에러를 반환하는지 `user_service` 단위 테스트로 검증한다.
4. chat 의 `user_usecase.go` 도 같은 방어를 넣는다. chat 도 recovery 인터셉터가 인증 뒤에 있어(`internal/server/grpc.go`) 인증 단계 패닉이 프로세스를 죽인다.

이 방어가 들어가기 전에는 api 의 `GetUsers` 를 부분 응답으로 바꾸지 않는다.

## 5. 함께 기록해 둔 작은 후속 과제

- **`tools/webrtc-adapter/index.html` connect 재클릭 시 리소스 누적** — 이전 `RTCPeerConnection` 과 이벤트 리스너가 정리되지 않는다. 동작은 유지된다.
- **run 스크립트의 `JWT_SECRET` 주입 실검증** — 스크립트는 서버와 어댑터에 같은 `JWT_SECRET` 을 넣고 `cmd/e2e-probe` 도 있지만, 로컬 api·Redis 를 띄운 상태에서 end-to-end 로 확인했다는 기록은 없다.
- **AuthMiddleware 가 gRPC status 가 아닌 원본 에러를 돌려준다** — `GetUserByID` 실패가 클라이언트에 `Unknown` 으로 간다.
- **`GetUsersByIDs` 가 `user:` 접두어 없이 MGET 한다** — 캐시에 절대 맞지 않는다. 지금은 호출부가 없다.
- **인증 분기에 `chat_store` 경로가 남아 있다** — chat 에서 복사해 온 것으로, signaling 에는 그 서비스가 없어 의미가 없다.

## 6. 함께 볼 문서

- [api-signaling.md](../backend/architect/api-signaling.md) — api ↔ signaling 계약
- [webrtc-signaling-flow.md](../backend/signaling/webrtc-signaling-flow.md) — 시그널링 전체 흐름
