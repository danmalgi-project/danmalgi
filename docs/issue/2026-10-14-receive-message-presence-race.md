# 접속 판정과 전달의 레이스 — 앱을 보고 있는데 푸시가 가거나, 아무 데도 안 가던 문제

채널별 `ReceiveMessage` 스트림 + Redis `online_users` 로 온라인을 판정하던 구조에서,
**판정 근거(Redis)와 전달 경로(메모리 큐)가 따로 움직여** 생기던 레이스들을 정리한다.

| 항목 | 내용 |
|---|---|
| 발견 | 2026-10 |
| 상태 | 서버 수정 완료, 클라이언트 전환 대기 |
| 브랜치 | `refactor/receive-message-user-stream` |
| 커밋 | `e9a93bf` refactor: ReceiveMessage 를 기기당 상시 스트림으로 전환하고 Redis 채널 시청 상태 제거 |
| 후속 | `821845a` refactor: ReceiveMessageRequest 의 channel_id 제거 (필드 1 `reserved`) |

---

## 1. 증상

| 증상 | 사용자가 겪은 것 |
|---|---|
| 앱을 보고 있는데 푸시가 온다 | 채팅방을 옮긴 직후, 또는 같은 방을 다시 열었을 때 열어 둔 방의 메시지가 알림으로 뜬다 |
| 메시지가 스트림으로도 푸시로도 오지 않는다 | 방에 막 들어간 순간 온 메시지가 화면에 안 그려지고 알림도 없다. 방을 다시 열거나 이전 메시지를 조회해야 보인다 |
| 같은 방을 다시 열면 실시간 수신이 멈춘다 | 재진입 후 새 메시지가 화면에 안 오고, 대신 푸시로 온다 |

모두 **간헐적**이고 타이밍에 좌우돼서 재현이 어려웠다.

---

## 2. 이전 구조

```mermaid
sequenceDiagram
    participant App as 앱
    participant H as ReceiveMessage
    participant R as Redis online_users
    participant Q as 전달 큐(메모리)
    participant S as SendMessage
    participant P as push goroutine

    App->>H: 채널 A 스트림 열기
    H->>R: HSET channel:A:online_users[device]=userID (TTL 2분)
    H->>Q: Add(A, device)

    S->>Q: Broadcast(A, msg)  ← 동기
    S-)P: go SendPushMessage(A, msg)
    P->>R: HVALS channel:A:online_users  ← 나중에, 별도 시점
    P->>P: 온라인 userID 가 아닌 기기 → FCM
```

온라인 판정은 **두 군데**에서 따로 일어났다.

| | 무엇을 보나 | 언제 |
|---|---|---|
| 스트림 전달 | 메모리 큐 `channelID → deviceID` | `SendMessage` 안에서 동기 |
| FCM 대상 판정 | Redis `channel:<id>:online_users` (userID 단위) | 별도 goroutine 에서 나중에 |

둘을 묶는 락이 없고, 갱신 순서도 보장되지 않았다. 아래 레이스는 전부 이 분리에서 나온다.

---

## 3. 레이스 시나리오

### 3-1. 채널 이동 사이의 공백 — 보고 있는데 푸시가 간다

채널 A 에서 B 로 옮기면 클라이언트는 A 스트림을 닫고 B 스트림을 연다.
그 사이에 기기는 **어느 채널의 `online_users` 에도 없다.**

```mermaid
sequenceDiagram
    participant App as 앱
    participant R as Redis
    participant Q as 큐
    participant S as SendMessage(B)

    App->>R: A 스트림 종료 → HDEL A[device]
    App->>Q: Del(A, device)
    Note over App,S: 공백 — A 에도 B 에도 없다
    S->>Q: Broadcast(B) → 큐 없음, 아무도 못 받음
    S->>R: HVALS B → 이 유저 없음 → FCM 발송
    App->>R: B 스트림 열기 → HSET B[device]
    App->>Q: Add(B, device)
```

결과: 이제 막 B 를 연 사용자에게 **B 의 메시지가 푸시로** 오고, 화면에는 그려지지 않는다.

### 3-2. Subscribe 내부 순서 — 아무 데도 안 간다

이전 `Subscribe` 는 Redis `HSET` 을 먼저 하고 그 다음에 큐를 만들었다.

```go
// ChatUseaseImpl.Subscribe (이전)
pipe.HSet(ctx, key, deviceID, userID)
pipe.HExpire(ctx, key, time.Minute*2, deviceID)
pipe.Exec(ctx)
ch := c.messageQueueManager.Add(channelID, deviceID)
```

`HSET` 과 `Add` 사이에 메시지가 오면:

1. `Broadcast` — 큐가 아직 없으니 전달 안 됨
2. push goroutine — Redis 에는 온라인이니 FCM 대상 아님

**스트림도 FCM 도 받지 못한다.** 메시지는 저장돼 있어 조회로만 보인다.

### 3-3. 판정 시점의 지연 — 같은 결과가 더 넓은 창에서

FCM 판정은 `go SendPushMessage(...)` 안에서 `HVALS` 와 `all_users` 조회(캐시 미스면 `device_store` gRPC 호출)를
거친 뒤에야 일어났다. `Broadcast` 시점과 판정 시점 사이에 상태가 바뀌면:

| 그 사이에 일어난 일 | Broadcast 시점 | 판정 시점 | 결과 |
|---|---|---|---|
| 기기가 스트림을 열었다 | 큐 없음 → 못 받음 | 온라인 → FCM 제외 | **유실** (3-2 와 같음) |
| 기기가 스트림을 닫았다 | 큐 있음 → 받음 | 오프라인 → FCM | **중복** (스트림 + 푸시) |

3-2 는 이 창의 특수한 경우다. 이 창은 `device_store` 응답 시간만큼 넓어진다.

### 3-4. 같은 기기 재구독 — 이전 스트림의 늦은 정리가 새 스트림을 지운다

같은 방을 다시 열면 이전 스트림의 종료와 새 스트림의 시작이 겹친다.
이전 `Add` 는 같은 `(channelID, deviceID)` 큐가 있으면 **그 큐를 그대로 돌려줬고**, 해제는 소유자를 구분하지 않았다.

```mermaid
sequenceDiagram
    participant Old as 이전 스트림
    participant New as 새 스트림
    participant R as Redis
    participant Q as 큐

    New->>R: HSET A[device]
    New->>Q: Add(A, device) → 기존 큐 공유
    Old->>R: (defer) HDEL A[device]  ← 새 스트림의 표식이 지워짐
    Old->>Q: (defer) Del(A, device)  ← 새 스트림이 읽던 큐가 맵에서 빠짐
    Note over New: 열려 있지만 받을 큐가 맵에 없다
    New->>R: 1분 뒤 RefreshState → 지워진 필드라 HEXPIRE 무효
```

결과: 새 스트림은 **살아 있지만 아무것도 받지 못하고**, Redis 에서도 오프라인이라 **푸시가 간다.**
클라이언트가 다시 연결할 때까지 이 상태가 유지된다.
또 두 스트림이 큐를 공유하는 동안에는 메시지가 먼저 읽는 쪽에만 간다.

### 3-5. 함께 있던 판정 오류 (레이스는 아님)

- **userID 단위 판정** — `online_users` 의 값(userID)으로 걸렀기 때문에, 폰이 방을 보고 있으면
  같은 계정의 태블릿에도 푸시가 가지 않았다.
- **프로세스 종료 후 2분** — 큐는 즉시 사라지는데 Redis 표식은 TTL(2분)까지 남아, 그동안 온 메시지는
  온라인 판정으로 FCM 제외 + 받을 큐 없음 → 유실.

---

## 4. 근본 원인

**"이 기기가 메시지를 받을 수 있는가" 를 두 저장소가 따로 답하고 있었다.**

- 채널 단위 구독이라, 채널 이동이라는 흔한 동작이 서버 상태를 두 번(해제·등록) 바꿨다 → 3-1
- 판정(Redis)과 전달(큐)이 원자적으로 묶이지 않았다 → 3-2, 3-3
- 구독에 소유자 개념이 없어 늦은 정리가 남의 상태를 지웠다 → 3-4

---

## 5. 해결

### 5-1. 스트림을 채널에서 떼어 냈다

`ReceiveMessage` 는 **기기당 하나**, 앱이 떠 있는 동안 유지하고 유저가 속한 모든 채널의 메시지를 받는다.
채널 이동은 서버 상태를 바꾸지 않는다 → **3-1 의 공백이 사라진다.**
요청의 `channel_id` 는 proto 에서 제거하고 필드 1 을 `reserved` 처리했다.

### 5-2. 전달 결과가 곧 판정이다

Redis `online_users`, `RefreshState`, `GetOfflineDevices` 를 지웠다.
메시지가 오면 `MessageQueueManager.Deliver` 가 **하나의 RLock 안에서** 멤버 기기 큐에 넣고,
**넣은 기기 목록**을 돌려준다. 그 목록에 없는 멤버 기기가 FCM 대상이다.

```go
// ChatUseaseImpl.deliver
delivered := c.messageQueueManager.Deliver(memberIDs, message)
for _, d := range devices {
    if _, ok := delivered[manager.DeviceKey{UserID: d.UserId, DeviceID: d.DeviceId}]; !ok {
        undelivered = append(undelivered, d)
    }
}
```

판정과 전달이 같은 맵, 같은 시점이므로 **한 기기에는 스트림과 FCM 중 정확히 하나만** 간다 → 3-2, 3-3 해소.
FCM goroutine 은 대상 목록을 인자로 받기만 하고 다시 판정하지 않는다.
판정 단위도 기기(`userID → deviceID`)라 3-5 의 userID 단위 문제도 같이 풀렸다.

> **후속 (2026-11-02):** 이후 "유저가 접속 중이면 그 유저의 어떤 기기에도 FCM 을 보내지 않는다" 를
> 도메인 규칙으로 정하고 FCM 판정을 다시 **userID 단위**로 바꿨다(`domain.PushTargets`).
> 3-5 의 동작(폰이 붙어 있으면 태블릿에 푸시 없음)은 이제 오류가 아니라 의도다.
> 판정 근거는 여전히 같은 `Deliver` 결과이므로 3-2, 3-3 의 레이스는 다시 생기지 않는다.

### 5-3. 구독에 소유자 ID 를 붙였다

`Add` 는 같은 기기의 기존 큐를 **닫고 교체**하며, 구독마다 UUID 를 준다.
`Del` 은 맵의 구독 ID 가 자기 것일 때만 지운다 → **3-4 해소.**
이전 스트림은 큐가 닫힌 것을 보고 정상 종료한다.

### 5-4. 락 규칙

| 연산 | 락 | 이유 |
|---|---|---|
| `Add`, `Del`, `CloseAll` (큐 close 포함) | `Lock` | close 와 send 가 겹치지 않게 |
| `Deliver` 의 send | `RLock` | 여러 메시지가 동시에 전달될 수 있게. send 는 논블로킹 |
| `Deliver` 의 포화 큐 evict | RUnlock 후 `Lock` 재획득, **구독 ID 확인 후** 제거 | 그 사이 같은 기기가 재구독했으면 새 구독을 지우지 않는다 |

**close 는 Lock 안에서만, send 는 RLock 안에서만** 하므로 닫힌 채널에 send 하는 panic 이 없다.

---

## 6. 남아 있는 창 — 의도된 것과 빈틈

레이스를 없앤 것이 아니라 **"판정과 전달이 어긋나는" 레이스를 없앤 것**이다. 아래는 여전히 남는다.

| 창 | 무슨 일이 생기나 | 성격 | 대응 |
|---|---|---|---|
| 재연결 사이에 온 메시지 | 큐가 없으니 FCM 으로 간다 | 의도 | 클라이언트가 재연결 후 `GetPreviousMessages` 로 메운다 |
| 네트워크가 그냥 끊김 | keepalive 감지까지 **최대 약 90초** 큐에만 쌓이고 FCM 이 안 간다 | ⚠ 빈틈 | keepalive 주기 단축 검토 ([presence-and-streaming.md #5](../backend/chat/02-domain/presence-and-streaming.md#5-끊김-감지는-keepalive-에-맡긴다)) |
| 큐 포화(100) | 그 기기를 evict, 그 메시지는 FCM 대상 | 의도 | 스트림 정상 종료 → 클라이언트 재연결·재동기화 |
| 멤버십 변경 | `all_users` 캐시 때문에 **최대 10분** 새 방 메시지가 늦고, 나간 방 메시지가 계속 온다 | ⚠ 빈틈 | api 가 멤버 변경 시 키를 지우기로 함 (적용 예정, [api-chat.md](../backend/architect/api-chat.md#멤버십-변경-시-캐시-삭제-api-담당-적용-예정)). 그전까지 클라이언트가 보완 |
| 동시 전송 간 순서 | 두 메시지가 동시에 `Deliver` 되면 큐 도착 순서가 메시지 ID 순서와 다를 수 있다 | 이전과 동일 | 클라이언트가 `message_id` 로 정렬 |
| 다중 인스턴스 | (아래 후속 이후) 접속 판정은 Redis presence 로 하지만 메시지가 인스턴스를 넘어가지 않아, 다른 인스턴스에 붙은 기기는 스트림도 FCM 도 받지 못한다 | ⚠ 전제 | 단일 인스턴스 전제 ([presence-and-streaming.md #7](../backend/chat/02-domain/presence-and-streaming.md#7-단일-인스턴스-전제)) |

> **후속 (2026-11-03):** 다른 인스턴스 접속분만 Redis presence(`presence:user:<id>` ZSET)로 판정하도록 바꿨다.
> 이 인스턴스의 판정은 여전히 `Deliver` 결과만 보고 자기 instanceID 멤버는 무시하므로 3-2, 3-3 은 재발하지 않는다.
> 멤버가 구독 ID 라 3-4 도 재발하지 않는다. 3-5 의 "종료 후 표식" 은 정상 종료 시 일괄 삭제, 비정상 종료 시 TTL 60초로 줄었다.
> 대신 다른 인스턴스 접속 유저는 이제 FCM 대신 **아무것도** 받지 않는다(인스턴스 간 전달 없음).

---

## 7. 검증

`internal/manager/test/message_queue_manager_test.go`

| 테스트 | 막는 레이스 |
|---|---|
| `TestAdd_SameDeviceReplacesAndClosesPrevious` | 3-4 큐 공유 |
| `TestDel_StaleSubscriptionKeepsNew` | 3-4 늦은 정리가 새 구독을 지움 |
| `TestDeliver_FullQueueEvictsAndExcludes` | 포화 기기가 "전달됨" 으로 잘못 판정됨 |
| `TestCloseAll_ClosesAllAndRejectsAdd` | 종료 중 들어온 구독이 열린 채 남음 |
| `TestConcurrent_AddDelDeliver` | close/send 경합 — `go test -race` 로 돌린다 |

`internal/usecase/test/chat_usecase_test.go` 는 "전달된 기기는 FCM 대상에서 빠진다" 를,
`internal/handler/test/chat_handler_test.go` 는 큐가 닫히면 스트림이 정상 종료되고 구독을 해제하는 것을 본다.

---

## 8. 클라이언트 영향

서버 쪽 레이스는 서버만 고쳐서는 닫히지 않는다. 클라이언트가 **채널마다 스트림을 여는 동작을 멈춰야** 3-1 이 사라진다.

- 앱 시작 시 스트림 1회 연결, 채널 이동 시 아무것도 안 함
- 정상 종료(status OK)로 끝나도 재연결 + 재동기화
- 이미 교체된 이전 스트림의 종료로는 재연결하지 않는다 (서로 끊는 루프 방지)

세부는 [chat-message-delivery.md](../architect/chat-message-delivery.md) 를 본다.

---

## 9. 함께 볼 문서

- [presence-and-streaming.md](../backend/chat/02-domain/presence-and-streaming.md) — 현재 온라인 판정·전달 규칙의 정본
- [push-delivery.md](../backend/chat/03-integration/push-delivery.md) — FCM 대상이 정해지는 방식
- [chat-message-delivery.md](../architect/chat-message-delivery.md) — 클라이언트 연결 규칙
