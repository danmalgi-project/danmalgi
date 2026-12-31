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

## 4. `user_store.GetUsers`의 동작이 signaling 안정성에 직결된다

api의 `GetUsers`는 **부분 응답을 돌려주지 않는다.** 요청한 id 중 하나라도 없으면 통째로 `NOT_FOUND`다. 빈 목록이나 일부 목록은 나가지 않는다.

> ⚠ signaling의 `user_service.go`는 `response.Users[0]`을 확인 없이 인덱싱한다. 응답이 비면 **index out of range 패닉**이다 ([이슈 기록](../../issue/2026-07-19-signaling-unknown-user-panic.md)).
> chat의 `user_usecase.go`도 같은 방식으로 인덱싱한다.

지금은 없는 유저가 에러로 오므로 `err != nil`에서 걸러진다. **`GetUsers`를 "없는 id는 빼고 반환"으로 바꾸려면 signaling과 chat의 방어가 먼저 들어가야 한다.** 순서를 바꾸면 두 프로세스가 패닉한다.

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
| `GetUsers`를 부분 응답으로 변경 | **signaling 프로세스 패닉** |
| `user.v1.User` 필드 번호 변경 | 트랙의 사용자 정보 오염 |

---

## 함께 볼 문서

- [signaling/overview.md](../signaling/overview.md): 시그널링 흐름
- [overview.md](overview.md): 서버 구성, 공유 Redis 키
- [grpc-contract.md](grpc-contract.md): proto 소유권과 인증 라우팅
- [auth-and-identity.md](../api/auth-and-identity.md): JWT 클레임
- [이슈 기록: 존재하지 않는 userId로 인한 signaling 패닉](../../issue/2026-07-19-signaling-unknown-user-panic.md)
