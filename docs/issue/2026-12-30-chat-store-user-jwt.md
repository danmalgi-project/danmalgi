# 유저 JWT로 chat의 서버 간 API를 부를 수 있는 보안 문제

chat은 `chat_store` 호출을 `SERVICE_JWT_SECRET`으로 검증한다. 유저 JWT인지는 구분하지 않는다.
이 값이 api의 `jwt.secret`과 같으면 유저 토큰을 가진 누구나 `chat_store`를 부를 수 있다.

| 항목 | 내용 |
| --- | --- |
| 발견 | 2026-12-30 (docs/backend 재구성 중 코드 읽기) |
| 상태 | 미해결 |
| 분류 | 보안 (인가) |
| 위치 | `backend/chat/pkg/util/token/token.go` (`ValidateService`), `internal/server/middleware/auth_dispatch.go`, `internal/handler/chat_store_handler.go`, `backend/api/.../chat/client/interceptor/JwtForwardingClientInterceptor.java` |

## 1. 원인

- api는 `chat_store`를 부를 때 서버 토큰을 만들지 않고 유저 JWT를 그대로 싣는다.
- `ValidateService`는 HMAC 서명과 `service` 또는 `sub` claim이 있는지만 본다. api의 유저 JWT와 pending 토큰은 둘 다 `sub`가 있다.
- 그래서 지금 api → chat 호출이 통하려면 두 secret이 같아야 한다. 같으면 앱이 받은 토큰도 통과한다.
- `chat_store`는 `chat.v1`과 같은 gRPC 서버와 포트에 있다.
- `GetUnreadCounts`는 요청의 `user_id`를 호출자와 비교하지 않는다.

## 2. 영향

두 secret이 같고 chat 포트에 닿을 수 있다는 조건에서 다음이 가능하다.

- `GetUnreadCounts`로 다른 유저의 채널별 안 읽은 수를 본다.
- `GetLastMessages`로 아무 채널의 마지막 메시지 내용과 작성자 id를 본다.
- 가입을 끝내지 않은 pending 토큰으로도 같다.

운영에서 두 값이 같은지, chat 포트가 어디까지 열려 있는지는 확인하지 않았다. 두 값이 다르면 이 문제는 없고 대신 api의 `chat_store` 호출이 모두 `UNAUTHENTICATED`가 된다.

## 3. 함께 확인한 것

chat은 기동할 때 `SERVICE_JWT_SECRET`과 `JWT_SECRET`이 비었는지 검사하지 않는다. `golang-jwt/jwt/v4` v4.5.2의 HMAC 검증은 빈 키를 거절하지 않는다. 환경 변수를 빠뜨리면 누구나 빈 키로 서명한 토큰이 통과한다.

## 4. 재현

실행하지 않음, 코드로 추론. 두 secret을 같게 두고, 로그인해서 받은 토큰으로 다른 `user_id`를 넣어 `chat_store.v1.ChatStoreService/GetUnreadCounts`를 부른다.

## 5. 해결 방향 (제안)

서버 사이 계약이 바뀌므로 [`docs/backend/architect/`](../backend/architect/README.md)에서 먼저 제안한다.

1. api가 별도 secret으로 서비스 토큰을 만들어 싣는다. 만료를 둔다.
2. chat의 `ValidateService`는 `service` claim을 요구하고, `userId`나 `pendingSessionId`가 있는 토큰을 거절한다.
3. chat은 두 secret이 비었거나 서로 같으면 기동에 실패한다.
4. `chat_store`를 외부에서 닿지 않는 포트로 옮길지 검토한다.
5. 회귀 테스트를 추가한다. 유저 JWT와 pending 토큰으로 부른 `chat_store`는 `UNAUTHENTICATED`여야 한다.

## 6. 함께 볼 문서

- [api-chat.md](../backend/architect/api-chat.md#api--chat-유저-jwt를-그대로-전달한다)
