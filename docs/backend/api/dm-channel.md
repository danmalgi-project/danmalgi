# DM 채널

채팅방이 왜 DMC와 UDMC 두 테이블로 나뉘는지, 1:1 방 중복 생성을 어떻게 막는지, 나가면 무엇이 지워지는지 정리한다.
두 테이블의 관계는 [overview.md](overview.md#데이터-지도)에, 용어는 [overview.md](overview.md#dmc와-udmc)에 있다.

## 채널 이름이 UDMC에 있는 이유

1:1 방의 이름은 상대방 이름이다. A에게는 "B", B에게는 "A"로 보여야 하므로 방 하나에 이름 하나를 둘 수 없다.
그래서 채널을 만들 때 참여자마다 자기를 뺀 나머지 참여자 이름을 `,`로 이어 UDMC `channel_name`에 넣는다.

- 그룹방도 같은 규칙이다. 참여자가 많으면 `channel_name` 32자 제한에 걸려 INSERT가 실패할 수 있다.
- 생성 시점의 스냅샷이다. 이후 참여자가 개명해도 바뀌지 않는다.
- 그룹방 이름을 바꾸면(`updateChannelName`) 그 채널의 UDMC 행 전부를 같은 값으로 덮는다. 참여자별 이름이 사라지고 전원이 같은 이름을 본다. 1:1 방은 `NotGroupChannelException`으로 막는다.

## 채널 생성

```mermaid
flowchart TB
    S["CreateDirectMessageChannel(friendIds)"] --> Q{"friendIds가 1명인가?"}
    Q -->|"예 (1:1)"| L["pg_advisory_xact_lock(참여자 해시)"]
    L --> F{"같은 참여자 집합의<br/>1:1 채널이 있나?"}
    F -->|"있고 다시 읽어도 있음"| R["기존 채널 반환"]
    F -->|"없음"| N
    Q -->|"아니오 (그룹)"| N["DMC INSERT<br/>isGroup = friendIds가 2명 이상"]
    N --> U["참여자 수만큼 UDMC INSERT"]
```

- 1:1만 중복을 막는다. 같은 멤버로 주제별 그룹방을 여러 개 만드는 것은 정상이다.
- `friendIds`가 비었거나 중복되거나 자기 자신을 포함하면 `DirectMessageGrpcValidator`가 막는다.

> ⚠ `friendIds`가 실제로 친구인지, 나를 차단했는지 보지 않는다. 아무 userId로나 채널을 만들 수 있다.

> ⚠ 참여자 인원 상한이 없다. `channel_name` 32자 제한에 먼저 걸린다.

> ⚠ `friendIds`가 실재하는 유저인지 미리 확인하지 않는다. `getReferenceById`로 참조만 만들고, 참여자 이름을 읽는 시점에 실패한다. 그 예외가 어떤 status로 나가는지는 확인하지 않았다(`INTERNAL`로 추정).

## 1:1 중복 방지

두 요청이 동시에 들어오면 "조회 → 없음 → 생성"이 둘 다 통과해 같은 쌍의 방이 2개 생긴다.
지금 스키마로는 UNIQUE 제약으로 막을 수 없다. "참여자 집합이 같다"는 여러 UDMC 행에 걸친 조건이라 한 행의 제약으로 표현되지 않는다.

그래서 PostgreSQL transaction advisory lock으로 직렬화한다. 키는 참여자 id를 정렬해 해시한 값이다(`ParticipantsLockKey`). 락을 먼저 잡고 조회해야 하고, 채널 생성과 같은 트랜잭션 안에서 잡아야 한다. 이 제약은 `UserDirectMessageChannelService.lockAndFindOneToOneChannelId` Javadoc에 있다.
이 락은 생성 dedupe 전용이다. 나가기는 같은 키를 잡지 않는다([나가기](#나가기)).

> ⚠ 1:1 유일성이 DB 제약이 아니다. advisory lock을 빼먹는 코드 경로가 생기면 조용히 중복 방이 생긴다. DMC에 쌍을 컬럼으로 두고 `WHERE is_group = false` partial unique index를 걸면 제약으로 옮길 수 있다. 스키마 변경·백필·기존 중복 정리가 필요해 하지 않았다.

### 조회 쿼리의 조건

`findChannelIdsByExactParticipants`의 조건은 하나도 뺄 수 없다.

| 조건 | 없으면 |
| --- | --- |
| `HAVING COUNT(u.id) = :participantCount` | 요청 참여자 중 일부만 있는 방에도 매칭된다 |
| `NOT EXISTS (그 외 참여자)` | 3인 방이 2인 조건에 오매칭된다 |
| `c.isGroup = false` | 그룹방에서 한 명이 나가 2행이 되면 1:1 조건에 걸린다. 성능 조건이 아니라 정확성 요건이다 |
| `ORDER BY c.id ASC` | 기존 중복 데이터가 있을 때 호출마다 다른 방을 고른다 |

### 찾은 채널이 살아 있다는 보장은 없다

나가기는 이 락을 기다리지 않는다. 그래서 dedupe 조회와 재로드 사이에 상대가 나가 방이 사라질 수 있다. 재로드가 비면 `NOT_FOUND`가 아니라 새 방을 만든다(`DirectMessageService.createChannel`, `findDirectMessage`).
중복 생성은 여전히 불가능하다. 생성은 참여자 락을 트랜잭션 끝까지 쥐므로 생성끼리는 직렬화되고, 나가기는 아무것도 만들지 않는다.

> ⚠ 생성이 곧 사라질 채널 id를 돌려줄 수 있다. dedupe로 채널을 돌려준 직후 상대가 나가면 클라이언트는 이미 없는 id를 쥔다. 클라이언트가 `NOT_FOUND`를 "방이 사라졌습니다"로 처리한다는 전제에 기댄다.

## 나가기

`DirectMessageService.leaveChannel`이 `isGroup`으로 갈린다.

| | 지우는 참여 행 | DMC 행 |
| --- | --- | --- |
| 1:1 | 참여자 전원분 | 삭제 |
| 그룹, 다른 참여자 있음 | 호출자 것만 | 유지 |
| 그룹, 마지막 한 명 | 호출자 것만 | 삭제 |

- 1:1은 양쪽에서 방이 사라진다. 한쪽만 지우면 상대 목록에 참여자 1명짜리 방이 남고, 같은 상대와 다시 시작할 때 `HAVING COUNT = 2`에 걸리지 않아 중복 방이 생긴다.
- 그룹은 혼자 남아도 유지한다. 남은 한 명이 계속 봐야 하는 방이다.
- 1:1 여부는 참여자 수가 아니라 `DirectMessageChannelEntity.isGroup`으로 본다. 그룹에서 한 명이 나가면 참여자가 2명이 되어 1:1과 구분되지 않는다.
- 참여하지 않은 방과 없는 방은 같은 `NOT_FOUND`로 끝난다. 예외 메시지도 같아야 한다. `GlobalGrpcExceptionHandler`가 메시지를 description으로 그대로 내보내므로, 문구가 갈리면 남의 방이 있는지 알려 주는 오라클이 된다.
- 메시지(chat)와 채널 이미지(R2)는 지우지 않는다. 둘 다 삭제 수단이 없다 → [overview.md](overview.md#지워지지-않는-것)

### 삭제 순서와 락

맨 앞에서 채널 단위 행 락을 잡고(`lockParticipants`), 그 목록으로 모든 판정을 한다.

1. 자식(UDMC) → 부모(DMC) 순서로 지운다. UDMC의 `@ManyToOne`에 cascade가 없어 DMC를 먼저 지우면 FK 위반이다.
2. 참여자 집합 해시가 아니라 `channelId`로 잠근다. 그룹은 같은 참여자 집합의 방을 여럿 가질 수 있어 집합이 채널을 식별하지 못한다.
3. 행 락은 나가기 트랜잭션 안에서 잡아야 한다. 락 조회 전용 메서드를 따로 둔 이유, FK가 `nullable = false`라 INNER join이 유지되어야 잠금이 무력화되지 않는다는 점, 3초 lock timeout은 `UserDirectMessageChannelJpaRepository.lockAllByDirectMessageChannelId` Javadoc에 있다.

"마지막 한 명"은 잠근 뒤 읽은 목록의 크기로 판정한다. 지우기 전에 참여자 수를 따로 COUNT하는 방식으로 되돌리면, 2인 그룹에서 둘이 동시에 나갈 때 양쪽 다 2를 읽어 아무도 방을 지우지 않고 참여자 0명 채널이 남는다.
1:1에서 둘이 동시에 나가면 뒤에 온 쪽은 빈 목록을 받아 `NOT_FOUND`로 끝난다.

> ⚠ 이름 변경과 나가기가 경쟁한다. `updateChannelName`은 UDMC 행도 DMC 행도 잠그지 않는다. 마지막 멤버가 나가는 것과 겹치면 `StaleStateException`이 날 수 있다.

### 나간 뒤

1:1에서 A가 나가면 방이 통째로 없어진다. 이후 A가 B와 다시 방을 만들면 새 채널이 생기고 이전 대화와 이어지지 않는다.
메시지는 chat에 남지만 클라이언트가 그 `channel_id`를 목록에서 얻을 수 없어 실사용으로는 닿지 않는다. 지워졌다는 뜻은 아니다.

상대방에게는 별도 알림이 없다. 다음 조회 때 반영된다.

- `GetDirectMessageChannelList`에서 방이 빠진다.
- `GetDirectMessageChannel`은 `NOT_FOUND`다(미참여와 같은 코드).

상대가 그 방을 열어 둔 상태면 chat 쪽 스트림은 그대로라 "메시지는 보내지는데 목록엔 없는" 과도기가 생길 수 있다. 나간 유저에게 새 메시지가 계속 가는 문제(chat의 채널 디바이스 캐시)는 [`../architect/api-chat.md`](../architect/api-chat.md)에 있다.

## 채널 이미지

채널 이미지 URL은 1시간짜리 presigned URL이라 캐시하면 안 된다. 업로드와 URL 발급 규칙은 [media-storage.md](media-storage.md)에 있다.

## 채널 목록 조회

`GetDirectMessageChannelList`는 마지막 메시지와 안 읽은 수를 함께 준다. 메시지는 api에 없으므로 chat에 배치로 묻는다.

- 채널 수와 무관하게 `GetLastMessages`, `GetUnreadCounts`를 한 번씩 순서대로 부른다. 반복문 안에서 원격 호출하지 않는다.
- chat 호출 실패는 예외가 아니라 빈 맵으로 degrade한다. 목록은 뜨고 마지막 메시지만 비거나 안 읽은 수만 0이 된다.
- 안 읽은 수 조회에는 호출자 본인 UDMC의 `joined_at`을 채널별로 싣는다.
- chat이 지키는 것과 채널 500개 초과 때 미리보기가 통째로 비는 문제는 [`../architect/api-chat.md`](../architect/api-chat.md)에 있다.

목록은 마지막 메시지를 채운 뒤에 정렬한다(`DirectMessageService.RECENT_CHANNEL_FIRST`). 최신 대화가 위, 마지막 메시지가 없는 채널은 뒤, 동률은 `dm_id` 내림차순이다. 빈 채널을 뒤로 보내는 이유는 코드 주석에 있다.
chat 장애로 배치 조회가 통째로 빈 맵이 되면 모든 채널이 "시간 없음" 그룹이 되어 `dm_id` 내림차순으로 보인다. 평소와 순서가 달라도 결정적이고, 장애가 끝나면 최신순으로 돌아온다.

> ⚠ N+1이 있다. `toDirectMessage`가 채널마다 `findAllByDirectMessageChannelId`로 참여자를 읽는다. 페이지네이션도 없어 채널 수만큼 쿼리와 정렬 비용이 커진다.

### `joined_at`

안 읽은 수를 물을 때 chat에 싣는 멤버십 가입 시각이다. 왜 싣는지, 지금 효과가 없는 이유는 [`../architect/api-chat.md`](../architect/api-chat.md)에 있다. api 쪽 사실은 이렇다.

- `@CreationTimestamp`라 UDMC 행이 생길 때 채워진다. 나가기가 행을 지우므로 다시 들어오면 새 행·새 시각이 된다.
- nullable이다. 컬럼을 추가하기 전에 있던 행은 null이고, null이면 chat에 보내지 않는다.
- 시각은 api 서버 시계이고 메시지 id는 chat 서버 시계다. api 시계가 앞서면 참여 직후 메시지가 카운트에서 빠질 수 있다.

> ⚠ 기존 UDMC 행의 `joined_at`은 null로 남아 있다. 초대 기능을 만들 때 `direct_message_channels.created_at`으로 백필한다. 지금은 채널 생성 시각과 같아 정확히 백필할 수 있다.

## 채널 단건 조회

`GetDirectMessageChannel`은 방 id 하나로 그 방을 준다. 푸시·딥링크로 특정 방에 바로 들어갈 때, 방 안에서 이름·이미지·참여자가 바뀐 것을 다시 읽을 때 쓴다.

- 마지막 메시지는 주지 않는다. chat을 부르지 않는다. 메시지는 방에 들어간 뒤 chat에서 직접 받고, 응답 형태도 Create/Update와 맞춘다.
- 채널 이미지 URL은 매번 새로 서명한다. 방에 오래 머무는 클라이언트에게는 이 재조회가 URL 갱신 수단이다.
- "목록과 같은 값"은 R2 key·이름·참여자가 같다는 뜻이다. presigned URL은 서명할 때마다 쿼리가 달라 문자열로 비교하면 다르다.
- 참여하지 않은 방과 없는 방은 둘 다 `NOT_FOUND`다. 1:1에서 상대가 나간 방도 사라졌으므로 `NOT_FOUND`다.
- 트랜잭션을 걸지 않는다. UDMC 조회와 참여자 조회가 따로 나가므로 그 사이에 누가 나가면 두 시점이 섞인 응답이 나올 수 있다. 다시 조회하면 맞춰지는 수준이라 감수한다.

## 함께 볼 문서

- [overview.md](overview.md) — DMC/UDMC, 지워지지 않는 것
- [media-storage.md](media-storage.md) — 채널 이미지 업로드와 presigned URL
- [`../architect/api-chat.md`](../architect/api-chat.md) — 마지막 메시지, 안 읽은 수, 푸시 대상
