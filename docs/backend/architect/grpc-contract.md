# gRPC 계약

서버 사이의 프로토콜 경계에서 지켜야 하는 규칙이다. proto의 **정본은 저장소 루트의 `proto/danmalgi`(external)와 `backend/proto/danmalgi`(internal)**이고, 이 문서는 왜 그렇게 나뉘어 있고 어기면 무엇이 깨지는지를 다룬다.

| 항목 | 내용 |
| --- | --- |
| 상태 | **완료** — 이 절차 이전에 구현된 동작을 정리한 문서. 빈틈을 고치는 변경은 새 제안으로 한다 |
| 확인 | api ✅ · chat ✅ · signaling ✅ |

---

## 1. 디렉터리 구조가 곧 인증 정책이다

```
proto/danmalgi/              ← external. 앱이 호출한다. 유저 JWT가 필요하다
├── auth/v1/
├── user/v1/
├── friend/v1/
├── relationship/v1/
├── dm/v1/
├── chat/v1/                 ← chat 소유
├── signaling/v1/            ← signaling 소유
└── etc/                     ← room.proto. 레거시
backend/proto/danmalgi/      ← internal. 서버끼리 호출한다
├── user_store/v1/
├── dm_store/v1/
├── device_store/v1/
└── chat_store/v1/           ← chat 소유 (방향이 반대다)
```

두 디렉터리는 **각각 import 루트**다. api의 `build.gradle`과 `backend/scripts/gen-proto.sh`가 모두 이 전제로 읽는다. 그래서 import 경로에 디렉터리 접두어가 없다.

```protobuf
import "user/v1/user.proto";            // ✅
import "danmalgi/user/v1/user.proto";   // ❌ 컴파일 실패
```

---

## 2. 누가 이 proto의 주인인가

| proto | `java_package` | 구현자 | api의 역할 |
| --- | --- | --- | --- |
| `auth`, `user`, `friend`, `relationship`, `dm` | 있음 | api | 서버 |
| `user_store`, `dm_store`, `device_store` | 있음 | api | 서버 |
| `chat_store` | 있음 | **chat** | **클라이언트** |
| `chat` | 없음 | chat | 없음. 앱이 직접 호출한다 |
| `signaling` | 없음 | signaling | 없음 |
| `etc/room` | 없음 | — | 없음. 쓰는 곳이 없다 |

`java_package`는 api가 Java 코드를 쓰는 proto에만 있다. 있다고 api가 구현자인 것은 아니다. `chat_store`는 chat이 구현하고 api는 스텁만 쓴다. 다른 `*_store`와 방향이 반대라 헷갈리기 쉽다.

세 서버가 같은 proto를 본다. 계약을 바꾸면 같은 PR에서 영향받는 서버의 생성물과 코드를 함께 고친다 ([proto-workflow.md](proto-workflow.md)).

---

## 3. 인증 라우팅

### api로 들어오는 호출

```mermaid
flowchart TB
    REQ["gRPC 요청"] --> F{"GrpcServiceInterceptorFilter"}
    F -->|"INTERNAL_SERVICES에 없음"| A["GrpcAuthInterceptor<br/>유저 JWT 검증"]
    F -->|"INTERNAL_SERVICES에 있음"| B["GrpcInternalAuthInterceptor"]
```

internal 서비스는 `GrpcServiceInterceptorFilter.INTERNAL_SERVICES`에 서비스 풀네임으로 등록한다. 이름 패턴으로는 가려낼 수 없다. proto의 `package`에는 `internal`이 없고(`user_store.v1`), `internal`은 **`java_package`에만** 있다(`com.danmalgi.backend.internal.*`). 디렉터리 이름에도 없다.

allowlist라서 **fail-closed**다. 새 internal 서비스의 등록을 잊으면 유저 JWT를 요구하게 되어 서버 간 호출이 `UNAUTHENTICATED`로 실패한다. 조용히 무인증으로 열리지는 않는다.

external RPC 중 인증을 건너뛰는 것과 pending 세션에 허용하는 것은 [auth-and-identity.md](../api/auth-and-identity.md)에 있다.

### ⚠ internal은 지금 무인증이다

`GrpcInternalAuthInterceptor`는 검증 없이 통과시킨다. internal 서비스는 external과 **같은 포트**(예제 설정은 8080)에 올라간다. 그 포트에 닿으면 누구나 `user_store.GetUsers` 같은 RPC를 부를 수 있다. 공유 시크릿 헤더나 mTLS peer 검증을 넣을 자리만 잡아 둔 상태다.

### chat으로 들어오는 호출

chat은 메서드 이름으로 `chat_store`와 나머지를 갈라 검증한다 ([api-chat.md](api-chat.md#3-인증-경계)).

---

## 4. 서버 간 호출의 신원

- **요청 메시지에 호출자의 `user_id`를 넣지 않는다.** 호출자가 남의 id를 보낼 수 있게 된다. api의 external RPC는 검증한 JWT에서 호출자를 알아낸다. `chat_store.GetUnreadCounts`의 `user_id`는 서버 간 요청이라 예외다. api가 JWT에서 꺼낸 값을 채운다.
- api → chat 호출은 앱이 보낸 유저 JWT를 `Authorization: Bearer` 헤더에 **그대로** 싣는다. 새 토큰을 발급하지 않는다.
- chat → api, signaling → api 호출에는 토큰이 실리지 않는다. 두 서버 모두 토큰 전달 인터셉터가 커넥션 생성 코드에서 주석 처리돼 있다. 지금 동작하는 것은 api의 internal이 열려 있어서다. api가 internal에 인증을 요구하면 **chat과 signaling의 유저 조회부터 깨진다.**

---

## 5. 버저닝

- 패키지와 디렉터리에 `v1`을 붙인다 (`dm.v1`, `dm/v1/`). 레거시 `etc/room.proto`는 예외다.
- 필드를 지우면 번호와 이름을 `reserved`로 막는다. 번호를 재사용하면 구버전 클라이언트가 **다른 타입으로 역직렬화**한다.

```protobuf
message User {
    reserved 5;
    reserved "oauth_type";
}
```

- v2 패키지를 만들기 전에 필드 추가로 해결되는지 먼저 본다.

---

## 6. 스트리밍

api가 구현하는 RPC는 **전부 unary**다. 스트림은 chat과 signaling이 구현하고 앱이 직접 연결한다.

| 스트림 | 서버 |
| --- | --- |
| `ChatService/ReceiveMessage` (server stream) | chat |
| `SignalingService/Signaling` (bidi stream) | signaling |

---

## 함께 볼 문서

- [overview.md](overview.md): 서버 구성과 호출 방향
- [proto-workflow.md](proto-workflow.md): proto를 바꾸는 절차
- [auth-and-identity.md](../api/auth-and-identity.md): JWT 클레임과 pending 허용 목록
- [error-catalog.md](../api/error-catalog.md): api의 예외 → status 매핑
