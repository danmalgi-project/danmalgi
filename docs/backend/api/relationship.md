# 친구 관계

친구 요청(`Relation`)과 친구 관계(`Friendship`)의 전이 규칙, 그리고 둘을 잇는 지점을 정리한다.
두 개념의 차이는 [overview.md](overview.md#relation과-friendship)에 있다.

## 두 테이블의 관계

```mermaid
flowchart LR
    R["<b>relations</b><br/>requester → receiver<br/>단방향 1행<br/>PENDING/ACCEPT/REJECT/CANCEL"]
    F["<b>friends</b><br/>user → friend<br/><b>양방향 2행</b><br/>ACCEPT/BLOCK/DELETE"]

    R -->|"receiver가 ACCEPT 하는 순간<br/>2행 동시 생성"| F
```

- `relations`는 요청의 기록이다. 수락·거절·취소해도 행을 지우지 않고 상태만 바꾼다.
- `friends`는 성립된 관계를 A→B, B→A 두 행으로 표현한다.
- `friends` 행을 만드는 코드 경로는 `RelationService.updateIncomingRequest` 한 곳이다. 두 행을 한 트랜잭션에서 만들므로 한쪽만 생기는 상태는 없다.

## Relation 상태 전이

proto가 의도하는 전이는 아래와 같다. `RelationshipStatus` 주석이 `ACCEPT`·`REJECT`·`PENDING`은 incoming에서만, `CANCEL`은 outgoing에서만 쓴다고 적는다.

```mermaid
stateDiagram-v2
    [*] --> PENDING : AddRelationship
    PENDING --> CANCEL : 요청자 (outgoing)
    PENDING --> ACCEPT : 수신자 (incoming)
    PENDING --> REJECT : 수신자 (incoming)
    ACCEPT --> [*]
    REJECT --> [*]
    CANCEL --> [*]
```

코드가 강제하는 것은 이 그림보다 적다. `RelationService.updateRelationshipStatus`는 두 가지만 본다.

1. `PENDING`인 요청만 바꿀 수 있다. 아니면 `RelationUpdateNotAllowedException`이다. 그래서 끝난 요청은 되돌릴 수 없다.
2. outgoing은 requester만, incoming은 receiver만 바꿀 수 있다. 아니면 `RelationAccessDeniedException`이다.

자기 자신에게 요청하는 것은 `RelationService.addRelationship`이 `IllegalArgumentException`으로 막는다.

> ⚠ 바꿀 상태값은 어느 경로에서도 검증하지 않는다. 위 그림의 "허용 전이"는 proto 주석에만 있는 규칙이다.
> - outgoing으로 `ACCEPT`를 보내면 요청자가 스스로 수락 상태로 바꾼다. `friends` 행은 incoming 경로에서만 생기므로 친구가 되지는 않고, 상태만 어긋난 요청이 남는다.
> - incoming으로 `CANCEL`을 보내면 수신자가 요청을 "요청자가 취소함" 상태로 바꾼다. `PENDING`을 보내면 아무것도 바뀌지 않는다.
>
> 이 검증 자리에 쓰려던 것으로 보이는 `InvalidRelationStatusException`은 던지는 곳이 없다 → [error-catalog.md](error-catalog.md#사용처-없는-예외)

## outgoing과 incoming

`relations` 한 행을 누구 관점에서 보느냐에 따라 API가 갈린다.

| | outgoing (내가 보낸) | incoming (내가 받은) |
| --- | --- | --- |
| 조회 조건 | `requester_id = me` | `receiver_id = me` |
| 응답의 `user` | receiver (상대) | requester (상대) |
| RPC | `GetOutgoingRelationshipList`, `UpdateOutgoingRelationshipStatus` | `GetIncomingRelationshipList`, `UpdateIncomingRelationshipStatus` |

두 경로 모두 응답의 `user`는 나 자신이 아니라 상대다. 목록에 내 얼굴이 뜨면 requester/receiver 매핑이 뒤집힌 것이다.

목록 조회와 update 뒤 돌려주는 목록은 모두 `PENDING`만 담는다. 수락·거절·취소된 요청은 목록에서 사라진다.
예외는 `AddRelationship`의 응답이다. `findAllByRequesterId`라 상태와 무관하게 내가 보낸 요청 전체를 돌려준다.

## 중복 방지가 없다

`relations`와 `friends`에 같은 쌍을 막는 UNIQUE 제약이 없고, `AddRelationship`도 기존 요청이나 친구 여부를 확인하지 않는다.

- 같은 상대에게 요청을 여러 번 보내면 `relations`에 `PENDING` 행이 여러 개 쌓인다.
- 그것들이 각각 수락되면 `friends`에 같은 쌍이 중복으로 생긴다.
- 이미 친구인 상대에게도 다시 요청할 수 있다.

친구 목록을 다루는 새 기능은 중복 행이 있을 수 있다는 전제로 작성한다. 제약을 추가하려면 기존 중복을 먼저 정리해야 한다 → [overview.md](overview.md#ddl-auto-update의-한계)

## Friendship 상태

```mermaid
stateDiagram-v2
    [*] --> ACCEPT : Relation 수락
    ACCEPT --> BLOCK : UpdateFriendStatus
    ACCEPT --> DELETE : UpdateFriendStatus
    BLOCK --> ACCEPT : UpdateFriendStatus
    BLOCK --> DELETE : UpdateFriendStatus
    DELETE --> ACCEPT : UpdateFriendStatus
```

- `FriendshipService.updateFriend`는 소유권(`findByIdAndUserId`)만 확인하고 어떤 상태로든 바꾼다. `Relation`과 달리 끝 상태가 없다.
- `DELETE`도 행을 지우지 않는 soft delete다.
- `updateFriend`는 내 쪽 1행만 바꾼다. A가 B를 `BLOCK`해도 B의 목록에서 A는 `ACCEPT`다. 차단 사실을 상대에게 드러내지 않는 효과가 있다.
- `getFriends`는 모든 상태를 그대로 돌려준다. `BLOCK`·`DELETE`를 거르는 것은 클라이언트 몫이다.
- 소유하지 않은 friendshipId에 나가는 status의 함정은 [error-catalog.md](error-catalog.md#이-매핑이-만드는-함정)에 있다.

> ⚠ 차단이 실효되지 않는다. `friends.status`는 표시용 플래그에 가깝다. 차단한 상대도 DM 채널을 만들 수 있고([dm-channel.md](dm-channel.md#채널-생성)), 그 상대의 메시지와 푸시도 그대로 온다. internal proto에 친구·차단 상태를 묻는 RPC가 없어 chat이 차단 여부를 알 수단도 없다.

## 전체 시나리오

```mermaid
sequenceDiagram
    participant A as A (요청자)
    participant S as api
    participant B as B (수신자)

    A->>S: AddRelationship(name, tag)
    Note over S: users에서 name+tag로 B 조회<br/>relations INSERT (PENDING)
    S-->>A: 내가 보낸 요청 전체

    B->>S: GetIncomingRelationshipList
    S-->>B: [A의 요청]

    B->>S: UpdateIncomingRelationshipStatus(ACCEPT)
    Note over S: relations.status = ACCEPT<br/>friends INSERT × 2 (A→B, B→A)
    S-->>B: 남은 incoming 목록 (해당 요청은 빠짐)

    A->>S: GetFriendList
    S-->>A: [B (ACCEPT)]

    A->>S: UpdateFriendStatus(BLOCK)
    Note over S: A→B 행만 BLOCK<br/>B→A 행은 ACCEPT 유지
```

## 친구 찾기는 name + tag로 한다

`AddRelationship`은 userId를 받지 않고 `name`+`tag`로 `users`를 찾는다. 못 찾으면 `RelationUserNotFoundException`(`NOT_FOUND`)이다.
그래서 `uk_users_name_tag`가 친구 추가의 전제다. 닉네임 변경 기능을 만들 때 이 결합을 고려한다.

상대가 맞는 사람인지 먼저 보여주려면 `UserService/SearchUser(name, tag)`를 부른다. 두 RPC는 같은 조회를 하지만 결과를 다르게 다룬다.

| | `SearchUser` | `AddRelationship` |
| --- | --- | --- |
| 못 찾음 | 빈 list (에러 아님) | `NOT_FOUND` |
| 자기 자신 | 빈 list | `INVALID_ARGUMENT` |
| `ACTIVE`가 아님 | 빈 list | 거르지 않고 요청을 만든다 |
| 입력 trim | 한다 | 안 한다 |
| 응답 | `SearchedUser` (email 없음) | `Relationship.user` (`User`, email 포함) |

응답이 list인 것은 이름만으로 찾는 확장을 위해서다. 지금은 0~1건이다.

> ⚠ status 필터와 trim이 두 경로에서 다르다. 검색에는 안 나오는데 요청은 가는 경우가 생긴다.

> ⚠ rate limit이 없다. 로그인한 유저는 태그를 무차별로 스캔할 수 있다.

## 함께 볼 문서

- [overview.md](overview.md) — `Relation`과 `Friendship`, name/tag 상한
- [dm-channel.md](dm-channel.md) — 친구 여부를 보지 않는 채널 생성
- [error-catalog.md](error-catalog.md) — `Relation` 예외의 status
