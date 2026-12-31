# api ↔ signaling 계약

**시그널링은 api 가 하지 않는다.** signaling 서버 소관이다.
이 문서는 그 경계에서 api 가 무엇을 제공하고, 무엇을 깨뜨릴 수 있는지만 다룬다.

| 항목 | 내용 |
| --- | --- |
| 상태 | **완료** — 이 절차 이전에 구현된 동작을 정리한 문서. 빈틈을 고치는 변경은 새 제안으로 한다 |
| 확인 | api ✅ · chat 해당 없음 · signaling ✅ |


> 시그널링 흐름 자체(SFU 토폴로지, offer 주체, 트랙 팬아웃, 재협상, 종료)는
> **[`docs/backend/signaling/webrtc-signaling-flow.md`](../signaling/webrtc-signaling-flow.md)** 가 정본이다. 여기서 복제하지 않는다.

---

## 1. api 의 역할은 두 가지뿐

```mermaid
flowchart LR
    App["앱"] -->|"Signaling 양방향 스트림<br/>JWT + channel_id"| RTC["signaling<br/>(SFU)"]
    App -->|"로그인"| API["api"]
    RTC -->|"① 토큰의 userId 로 유저 조회<br/>user_store.GetUsers / Redis user:{id}"| API
    API -.->|"② JWT 발급<br/>(userId + deviceId 클레임)"| App
```

| 역할 | 어디서 |
|---|---|
| **JWT 발급** | api `JwtTokenProvider` — signaling 이 이 토큰을 같은 시크릿으로 검증한다 |
| **유저 프로필 제공** | `user_store.GetUsers` + Redis `user:{id}` |

그 외(SDP, ICE, 트랙, 채널 상태)는 전부 signaling 안에서 끝난다.
**api 코드에 통화 관련 상태가 없는 것이 정상이다.**

---

## 2. proto 소유권

`proto/danmalgi/signaling/v1/signaling.proto` 는 api 의 proto 소스 경로에도 들어 있지만
`java_package` 가 **없다**. 즉:

- api 는 `SignalingService` 를 **구현하지 않는다**
- Java 코드도 생성되지 않는다
- 공개 proto 디렉터리를 통째로 읽기 때문에 파일만 함께 딸려 온다

→ [grpc-contract.md](grpc-contract.md#2-누가-이-proto-의-주인인가)

### 계약 표면 (참고용)
| 메시지 | 방향 | oneof |
|---|---|---|
| `SignalingRequest` | C → S | `answer`, `candidate` |
| `SignalingResponse` | S → C | `offer`, `answer`*, `candidate` |

<sub>* proto 에 정의만 있고 서버는 보내지 않는다</sub>

`Offer.joined_user_tracks` 가 참여자 트랙 목록을 싣는데, 그 안의 `UserTrack.user` 가
**`user.v1.User`** 다. 이 타입이 api 와의 유일한 데이터 접점이다.

| `TrackType` | 값 |
|---|---|
| `AUDIO` / `CAM_AUDIO` / `CAM_VIDEO` / `SCREEN_AUDIO` / `SCREEN_VIDEO` | 0~4 |

---

## 3. JWT 는 두 서버가 공유한다

signaling 은 스트림 개시 시 메타데이터의 `authorization` 을 **같은 HS256 시크릿으로**
검증하고, `userId` 로 `GetUserByID` 를 호출한다.

따라서 **api 의 `jwt.secret` 과 signaling 의 `JWT_SECRET` 은 같은 값이어야 한다.** 어긋나면 로그인은 되는데
통화만 안 되는 형태로 나타난다.

### deviceId 클레임이 presence 키다
signaling 은 Redis presence Hash 의 **field 로 `deviceId`** 를 쓴다.
api `JwtTokenProvider` 가 `deviceId` 를 필수 클레임으로 강제하는 이유가 여기에도 있다.

> **같은 deviceId 로 두 연결이 붙으면** 한 칸을 공유해서,
> 한쪽 종료가 상대의 presence 까지 지운다. 클라이언트가 연결마다 고유한
> deviceId 를 만들어야 한다는 뜻이다 — 서버가 강제하지 않는다.

### ⚠️ JWT 에 만료가 없다
[auth-and-identity.md](../api/02-domain/auth-and-identity.md#6-jwt) 참고. 통화 세션에도 그대로 적용된다.

---

## 4. `user_store.GetUsers` 가 유저를 돌려주지 않으면 연결을 거부한다

api 의 `UserService.getUsers` 는 **부분 응답을 돌려주지 않는다.**

```java
Set<Long> foundIds = result.stream().map(User::getId).collect(Collectors.toSet());
for (Long id : userIds) {
    if (!foundIds.contains(id)) {
        throw new UserNotFoundException("user not found: " + id);
    }
}
```

요청한 id 중 **하나라도 없으면 통째로 `NOT_FOUND`** 다. 빈 목록이나 일부 목록이 나가지 않는다.

signaling 과 chat 은 이 응답 형태에 기대지 않는다. `GetUserByID` 와 `AuthMiddleware` 는 이렇게 처리한다.

| api 응답 | `GetUserByID` 결과 | `AuthMiddleware` 응답 |
|---|---|---|
| `NOT_FOUND` 에러 | `domain.ErrUserNotFound` | `Unauthenticated` |
| 에러 없이 빈 목록 | `domain.ErrUserNotFound` | `Unauthenticated` |
| 그 밖의 gRPC 에러 (`UNAVAILABLE` 등) | 에러 | api 가 준 코드 그대로 |
| status 가 없는 에러 (Redis 장애 등) | 에러 | `Internal` |

토큰의 유저가 없으면 api 가 어느 쪽으로 답하든 `Unauthenticated` 로 거부한다.
그래서 api 가 "없는 id 는 빼고 반환" 으로 바뀌어도 서버는 죽지 않고, 클라이언트가 받는 코드도 같다.

> 예전에는 두 서버가 `response.Users[0]` 을 그대로 꺼내서, 빈 목록이 오면 index out of range 패닉으로 프로세스가 죽을 수 있었다.
> recovery 인터셉터도 인증 인터셉터 뒤에 있어 인증 단계의 패닉을 잡지 못했다.
> 지금은 빈 목록을 검사하고, recovery 를 체인 맨 앞에 둔다.
> 패닉은 서버 로그에 스택과 함께 남고, 클라이언트에는 `Internal` 만 간다.
>
> pion 콜백(`OnTrack`) 같은 별도 goroutine 의 패닉은 여전히 recovery 가 닿지 않는다.
> 그 경로의 `GetUserByID` 는 위 처리로 패닉 대신 에러를 돌려준다.

### 프로필 이미지 URL 도 같은 이유로 조립 후 캐시한다
signaling 은 Redis `user:{id}` 를 직접 읽는다. 캐시에 R2 key 가 들어 있으면
통화 화면의 프로필 이미지가 깨진다 → [api-chat.md](api-chat.md#2-유저-조회--user_store-와-redis-userid)

---

## 5. 채널 id 의 의미

시그널링 스트림은 `channel_id` 로 방을 고른다.
이 값은 api 의 `direct_message_channels.id` 와 **같은 공간**이다.

- 즉 DM 채널이 곧 통화방이다
- ⚠️ 다만 **signaling 은 참여 자격을 api 에 확인하지 않는다.**
  UDMC 에 없는 사람도 channel_id 만 알면 붙을 수 있다
- api 는 방을 나갈 때 채널을 지운다(1:1 은 바로, 그룹은 마지막 멤버가 나갈 때). signaling 은 이를 모르므로
  **지워진 channel_id 로도 통화방이 열린다**

---

## 6. api 를 고칠 때 signaling 을 깨뜨리는 변경

| 변경 | 증상 |
|---|---|
| `jwt.secret` 을 한쪽만 교체 | 로그인은 되는데 통화 연결만 실패 |
| JWT 에서 `deviceId` 클레임 제거 | presence 등록 불가 |
| `user:{id}` 키 접두사 변경 (`computePrefixWith`) | 캐시 히트 0%, gRPC 폴백 폭증 |
| `user:{id}` 값에 R2 key 저장 | 통화 화면 프로필 이미지 깨짐 |
| `user.v1.User` 필드 번호 변경 | 트랙의 사용자 정보 오염 |

---

## 7. 함께 볼 문서

- [`docs/backend/signaling/webrtc-signaling-flow.md`](../signaling/webrtc-signaling-flow.md) — 시그널링 전체 흐름 (정본)
- [grpc-contract.md](grpc-contract.md) — proto 소유권과 인증 라우팅
- [auth-and-identity.md](../api/02-domain/auth-and-identity.md) — JWT 클레임
