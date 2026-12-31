# api ↔ signaling 계약

통화는 signaling 소관이고 api는 시그널링을 하지 않는다. 이 문서는 그 경계에서 api가 무엇을 제공하고 무엇을 깨뜨릴 수 있는지를 다룬다.

| 항목 | 내용 |
| --- | --- |
| 상태 | **완료** — 이 절차 이전에 구현된 동작을 정리한 문서. 빈틈을 고치는 변경은 새 제안으로 한다 |
| 확인 | api ✅ · chat 해당 없음 · signaling ✅ |

시그널링 흐름(SFU 토폴로지, offer 주체, 트랙 팬아웃, 재협상, 종료)은 [signaling/overview.md](../signaling/overview.md)에서 시작한다.

---

## 1. api의 역할은 두 가지다

```mermaid
flowchart LR
    App["앱"] -->|"Signaling 양방향 스트림<br/>JWT + channel_id"| RTC["signaling<br/>(SFU)"]
    App -->|"로그인"| API["api"]
    API -.->|"① JWT 발급<br/>(userId + deviceId 클레임)"| App
    RTC -->|"② Redis user:{id}"| RD[("Redis")]
    RTC -->|"② 없으면 user_store.GetUsers"| API
```

| 역할 | 내용 |
| --- | --- |
| JWT 발급 | signaling이 같은 시크릿으로 검증한다 |
| 유저 프로필 제공 | Redis `user:{id}`와 `user_store.GetUsers` |

SDP, ICE, 트랙, 통화방 상태는 signaling 안에서 끝난다. api 코드에 통화 상태가 없는 것이 정상이다.

---

## 2. proto

`signaling.v1.SignalingService`는 signaling이 구현한다. api는 구현하지 않는다. api의 Gradle 빌드는 `proto/danmalgi`를 통째로 컴파일하므로 이 proto의 Java 코드도 생성되지만 api는 쓰지 않는다 ([grpc-contract.md](grpc-contract.md#2-누가-이-proto의-주인인가)).

`UserTrack.user`가 **`user.v1.User`**다. 메시지 타입으로는 이것이 api와의 유일한 접점이다.

---

## 3. JWT는 두 서버가 공유한다

signaling은 스트림을 열 때 metadata의 `authorization`을 **같은 HS256 시크릿**으로 검증하고, `userId`로 유저를 조회한다.

따라서 **api의 `jwt.secret`과 signaling의 `JWT_SECRET`은 같은 값이어야 한다.** 어긋나면 로그인은 되는데 통화만 안 된다.

`userId`와 `deviceId` 클레임이 둘 다 있어야 한다. `deviceId`는 연결마다 달라야 한다. 이유는 [signaling/overview.md](../signaling/overview.md)에 있다.

> ⚠ JWT에 만료가 없다. 통화 인증에도 그대로 적용된다 ([auth-and-identity.md](../api/auth-and-identity.md)).

---

## 4. `user_store.GetUsers`가 유저를 돌려주지 않으면 연결을 거부한다

api의 `GetUsers`는 **부분 응답을 돌려주지 않는다.** 요청한 id 중 하나라도 없으면 통째로 `NOT_FOUND`다. 빈 목록이나 일부 목록은 나가지 않는다.

signaling과 chat은 이 응답 형태에 기대지 않는다. `GetUserByID`와 `AuthMiddleware`는 이렇게 처리한다.

| api 응답 | `GetUserByID` 결과 | `AuthMiddleware` 응답 |
| --- | --- | --- |
| `NOT_FOUND` 에러 | `domain.ErrUserNotFound` | `Unauthenticated` |
| 에러 없이 빈 목록 | `domain.ErrUserNotFound` | `Unauthenticated` |
| 그 밖의 gRPC 에러 (`UNAVAILABLE` 등) | 에러 | api가 준 코드 그대로 |
| status가 없는 에러 (Redis 장애 등) | 에러 | `Internal` |

그래서 api가 "없는 id는 빼고 반환"으로 바뀌어도 서버는 죽지 않고, 클라이언트가 받는 코드도 같다. 빈 목록 검사를 지우면 `Users[0]` 인덱싱이 다시 패닉한다.

recovery 인터셉터는 unary·stream 체인 맨 앞에 있어 인증 단계의 패닉도 잡는다. 패닉은 메서드·스택과 함께 서버 로그에 남고, 클라이언트에는 `Internal`만 간다.

> ⚠ pion 콜백(`OnTrack`) 같은 별도 goroutine의 패닉은 recovery가 닿지 않는다. 그 경로의 `GetUserByID`는 위 처리로 패닉 대신 에러를 돌려준다.

signaling은 Redis `user:{id}`도 직접 읽는다. 값 모양과 키 접두의 계약은 [overview.md](overview.md#userid)에 있다.

---

## 5. 채널 id의 의미

시그널링 스트림은 metadata의 `channel_id`로 통화방을 고른다. 이 값은 api의 `direct_message_channels.id`와 **같은 공간**이다. DM 채널이 곧 통화방이다.

> ⚠ **signaling은 참여 자격을 api에 확인하지 않는다.** 채널 멤버가 아니어도 `channel_id`를 알면 붙을 수 있다.
>
> ⚠ api는 방을 나갈 때 채널을 지운다(1:1은 바로, 그룹은 마지막 멤버가 나갈 때). signaling은 이를 모르므로 **지워진 `channel_id`로도 통화방이 열린다.**

---

## 6. api를 고칠 때 signaling을 깨뜨리는 변경

| 변경 | 증상 |
| --- | --- |
| `jwt.secret`을 한쪽만 교체 | 로그인은 되는데 통화 연결만 실패 |
| JWT에서 `userId` 또는 `deviceId` 클레임 제거 | 통화 연결 인증 실패 |
| `user:{id}` 키 접두 변경 (`computePrefixWith`) | 캐시 히트 감소, `GetUsers` 호출 증가 ([overview.md](overview.md#userid)) |
| `user:{id}` 값에 R2 key 저장 | 통화 화면 프로필 이미지 깨짐 |
| `user.v1.User` 필드 번호 변경 | 트랙의 사용자 정보 오염 |

---

## 함께 볼 문서

- [signaling/overview.md](../signaling/overview.md): 시그널링 흐름
- [overview.md](overview.md): 서버 구성, 공유 Redis 키
- [grpc-contract.md](grpc-contract.md): proto 소유권과 인증 라우팅
- [auth-and-identity.md](../api/auth-and-identity.md): JWT 클레임
