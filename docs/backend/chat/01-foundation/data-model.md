# 데이터 모델

데이터가 **세 곳에 나뉘어 있고, 그중 하나(Redis 유저 캐시)는 이 서버가 쓰지도 않는다.**
어디에 무엇이 있고 어느 것이 정본인지를 적는다.

---

## 1. 큰 그림

```mermaid
flowchart TB
    subgraph own["이 서버가 정본을 가진 것"]
        CS[("Cassandra<br/>channel_messages<br/>메시지 본문")]
        RC[("Cassandra<br/>channel_read_cursors<br/>읽은 위치")]
        R2[("R2<br/>첨부 객체")]
    end
    subgraph cache["캐시 — 정본은 api"]
        ALL[("Redis<br/>channel:*:all_users<br/>채널 디바이스")]
        USR[("Redis<br/>user:*<br/>유저 프로필")]
    end
    subgraph mem["프로세스 메모리 — 재시작하면 사라진다"]
        Q["전달 큐<br/>userID → deviceID → chan"]
    end
```

정본이 이 서버에 있는 것은 **메시지, 첨부, 읽은 위치** 셋뿐이다. 나머지는 잃어도 다시 받아올 수 있다.
접속 상태의 정본은 **전달 큐에 들어 있다는 것 자체**다. Redis `presence:user:<id>` 는 다른 인스턴스가
이 기기의 접속을 알 수 있게 남기는 표식일 뿐이다 ([3절](#3-redis--api-쪽-캐시와-presence),
([presence-and-streaming.md](../02-domain/presence-and-streaming.md#2-온라인-은-전달-큐에-있느냐다)).

---

## 2. Cassandra — 메시지 정본

```mermaid
erDiagram
    channel_messages {
        bigint channel_id PK "파티션 키 = 채널"
        bigint id PK "클러스터링 키, snowflake, DESC"
        text user_id "숫자를 문자열로 저장 ⚠"
        text content
        text file "R2 key (URL 아님)"
        int status "항상 0 ⚠"
        timestamp created_at
        timestamp updated_at "생성 시 null"
    }
```

설계 의도와 결과:

- **파티션 = 채널.** 한 채널의 메시지가 한 파티션에 모이고 `id DESC` 로 정렬된다.
  그래서 최신 조회는 `LIMIT 1`, 과거 조회는 `id < ?` 만으로 끝난다 — 정렬 절이 필요 없다.
- **`id` 가 snowflake 라서 정렬 키로 쓸 수 있다.** 시간 필드로 정렬하지 않는 이유가 이것이다.
- `user_id` 가 `text` 다. 그래서 도메인 타입도 문자열로 들고 다니고, 숫자가 필요한 경계
  (채널 미리보기)에서만 파싱한다. **파싱 실패는 조용히 그 채널을 건너뛴다.**
- `status` 컬럼은 insert 시 `0` 으로 고정이고 아무도 갱신하지 않는다.
  수정·삭제는 상태 전이가 아니라 행 자체를 바꾸는 방식이라 **이 컬럼은 사실상 죽은 필드**다.

### 읽은 위치 — `channel_read_cursors`

```mermaid
erDiagram
    channel_read_cursors {
        bigint user_id PK "파티션 키 = 유저"
        bigint channel_id PK "클러스터링 키"
        bigint last_read_message_id "snowflake, 앞으로만 이동"
        timestamp updated_at
    }
```

- **파티션 = 유저.** 목록 조회 한 번에 파티션 하나만 읽으면 그 유저의 모든 채널 읽은 위치가 나온다.
- `user_id` 가 여기서는 `bigint` 다 (`channel_messages.user_id` 는 `text`). 비교는 usecase 에서 문자열로 바꿔서 한다.
- 쓰기는 `ChatService/MarkAsRead` 하나다. 읽고 비교한 뒤 더 클 때만 덮어쓴다 (LWT 아님).
  같은 유저의 기기가 동시에 쓰면 위치가 잠시 뒤로 갈 수 있고, 다음 호출에서 바로잡힌다.
- 미래 시각(현재 + 1분 초과)의 message_id 는 거부한다. 앞으로만 가는 값이라 한 번 오염되면 되돌릴 수 없다.
- 안 읽은 수는 저장하지 않는다. `ChatStoreService/GetUnreadCounts` 가 요청 때 `channel_messages` 에서
  `id > max(읽은 위치, joined_at 하한)` 을 본인 메시지 제외하고 100건까지만 센다.
  삭제는 행 삭제라 자동으로 빠진다.

> ⚠ 스키마는 `erd.cql` 파일 하나를 사람이 적용한다. 마이그레이션 도구도, 적용 이력도 없다.
> `channel_read_cursors` 가 없는 환경에서는 `GetUnreadCounts` 가 전체 실패한다. 서버 배포 전에 테이블을 만든다.

---

## 3. Redis — api 쪽 캐시와 presence

| 키 | 타입 | 값 | 만료 | 정본 |
|---|---|---|---|---|
| `channel:<id>:all_users` | Set | 디바이스 JSON | 키 단위 10분 | api (`device_store`) |
| `user:<id>` | String | 유저 JSON | api 가 정한다 | api |
| `presence:user:<id>` | ZSET | 멤버 `<instanceID>:<subscriptionID>`, score 만료 시각(ms) | 멤버 60초(score), 키 60초 | **이 서버** |

앞의 둘은 api 데이터를 받아오는 읽기 캐시다. 이 서버가 쓰는 것은 `presence:user:<id>` 하나이고,
**다른 인스턴스의 FCM 판정에만** 쓴다. 이 인스턴스의 판정과 전달은 여전히 전달 큐가 근거다
([presence-and-streaming.md #2](../02-domain/presence-and-streaming.md#다른-인스턴스는-redis-presence-로-본다)).
접속 상태를 채널별 Redis 해시로 들고 있던 이전 구조(`channel:<id>:online_users`, 필드 TTL)와는 다르다 —
필드 만료를 ZSET score 로 대신하므로 `HEXPIRE` 를 쓰지 않고, **Redis 7.4 의존은 없다.**

### 유저 캐시는 읽기 전용이다

`user:<id>` 를 **쓰는 코드가 chat 에 없다.** 채우는 것도 무효화하는 것도 api 다.
그래서 프로필 변경이 채팅 화면에 늦게 반영되는 문제는 이 서버에서 고칠 수 없고,
캐시가 비어 있으면 매 요청이 api 왕복으로 이어진다 ([api-chat.md](../../architect/api-chat.md#2-유저-조회--user_store-와-redis-userid)).

---

## 4. R2 와 프로세스 메모리

**R2** — 객체 이름은 `uuid + 확장자` 뿐이다. 채널도 유저도 key 에 들어가지 않아서
**객체만 보고는 누구 것인지 알 수 없다.** 정리 작업을 만들려면 별도 색인이 필요하다.
자세한 규칙은 [file-storage.md](../03-integration/file-storage.md).

**전달 큐** — 유저별·디바이스별 채널(`chan`)이 프로세스 메모리에 있다. 재시작하면 사라지고,
다른 인스턴스와 공유되지 않는다(접속 여부만 Redis presence 로 알린다). 저장소가 아니라 **지금 연결된 기기가 누구인지를 나타내는
상태이자 전달 중인 메시지의 임시 버퍼**로 함께 쓰인다
([presence-and-streaming.md](../02-domain/presence-and-streaming.md)).

---

## 5. 알려진 빈틈

| 항목 | 현재 상태 |
|---|---|
| 스키마 마이그레이션 | **없음** — `erd.cql` 을 사람이 적용한다. 컬럼 추가는 수동 반영 |
| `status` 컬럼 | **죽은 필드** — 항상 `0`. 지울지 쓸지 결정되지 않았다 |
| 키 포맷의 단일 소스 | **부분적** — `channel:*` 키는 이제 `channel:<id>:all_users` 하나(`push_usecase.go`)뿐이지만 헬퍼 없이 문자열로 만든다. 유저 캐시 키만 헬퍼로 묶여 있다 |
| 첨부-메시지 연결 | **단방향** — 메시지에서 key 는 알지만 key 에서 메시지를 못 찾는다 |

---

## 6. 함께 볼 문서

- [message-lifecycle.md](../02-domain/message-lifecycle.md) — 이 스키마 위에서 메시지가 어떻게 움직이나
- [presence-and-streaming.md](../02-domain/presence-and-streaming.md) — 전달 큐를 누가 언제 쓰나
- [file-storage.md](../03-integration/file-storage.md) — R2 key 와 URL 규칙
