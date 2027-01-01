# signaling 개요

signaling은 채널(통화방)마다 참가자의 오디오를 받아 같은 채널의 다른 참가자에게 되쏘는 SFU 서버다.
클라이언트와는 gRPC 서비스 `SignalingService` 하나로 통신한다. 이 문서는 구조와 서버가 들고 있는 상태를 다룬다.

## 1. SFU 토폴로지

```mermaid
flowchart LR
    A["Client A<br/>user 1 / web-1"]
    B["Client B<br/>user 2 / web-2"]
    C["Client C<br/>user 3 / web-3"]

    S{{"signaling<br/><b>SFU</b><br/>channel 42"}}

    A <==>|"gRPC stream<br/>+ SRTP"| S
    B <==>|"gRPC stream<br/>+ SRTP"| S
    C <==>|"gRPC stream<br/>+ SRTP"| S

    S -.->|"A의 트랙"| B
    S -.->|"A의 트랙"| C
    S -.->|"B의 트랙"| A
    S -.->|"C의 트랙"| A
```

클라이언트끼리 P2P를 맺지 않는다. 각 클라이언트는 서버와 PeerConnection 하나만 맺고, 서버가 트랙을 다른 참가자에게 되쏜다.

## 2. RPC 두 개

메시지 정의는 `proto/danmalgi/signaling/v1/signaling.proto`가 정본이다.

| RPC | 형태 | 하는 일 |
| --- | --- | --- |
| `Signaling` | 양방향 스트림 | offer, answer, candidate를 주고받는다. 스트림 하나가 참가자 하나다. 스트림이 열리면 입장하고, 끝나면 퇴장한다. |
| `GetChannelCallStartedAt` | unary | 채널 통화방의 통화 시작 시각을 돌려준다. |

두 RPC 모두 사용자 JWT 인증을 거친다. 인증 흐름은 [connection-lifecycle.md](connection-lifecycle.md#1-연결-수립)에 있다.
`Signaling`의 스트림 수명주기는 [connection-lifecycle.md](connection-lifecycle.md), 트랙 팬아웃과 재협상은 [track-fanout.md](track-fanout.md)에 있다.

### `GetChannelCallStartedAt`

클라이언트가 `now - started_at`으로 통화 경과 시간을 계산하는 데 쓴다.

- `channel_id`가 0 이하이면 `InvalidArgument`를 돌려준다.
- 통화 중이면 `started_at`에 첫 참가자가 들어온 시각을 담는다. 모두 나갔다가 다시 들어오면 그때 새로 기록한다.
- 통화 중이 아니면 에러가 아니다. `started_at`이 빈 응답을 `OK`로 돌려준다. `started_at`이 `optional`인 이유는 "통화 중 아님"과 "시각 0"을 클라이언트가 구분하게 하려는 것이다.
- "통화 중"은 그 채널의 참가자(wrapper)가 1명 이상인 상태다. shard가 있는지로 판정하지 않는다. 이유는 [connection-lifecycle.md](connection-lifecycle.md#5-채널-상태shard의-생성과-삭제)에 있다.
- 이 RPC는 읽기 전용 접근자(`GetCallStartedAt`)를 써서 shard를 만들지 않는다. 임의의 `channel_id` 조회가 메모리를 늘리지 않게 하려는 것이다.
- 채널 멤버십을 확인하지 않는다. 인증된 사용자는 아무 `channel_id`나 조회할 수 있다. `Signaling`이 참여 자격을 확인하지 않는 것과 같은 빈틈이다. 정본은 [api-signaling.md](../architect/api-signaling.md)에 있다.

## 3. offer는 서버만 만든다

```mermaid
flowchart LR
    subgraph C["Client"]
        CA["answer 생성"]
        CC["candidate 수집"]
    end

    subgraph S["Server"]
        SO["<b>offer 생성</b><br/>CreateOffer<br/>SetLocalDescription"]
        SC["candidate 수집"]
    end

    SO ==>|"① offer"| CA
    CA ==>|"② answer"| SO
    SC <-->|"③ candidate (양방향, trickle)"| CC
```

클라이언트가 offer를 보낼 경로는 없다. `SignalingRequestInfo`에 offer 필드가 없다.
서버는 `SignalingResponseInfo`의 `answer`를 보내지 않는다. proto에 정의만 있다.
클라이언트가 마이크를 나중에 켜도 재협상은 서버가 시작한다.

## 4. 컴포넌트 맵

```mermaid
flowchart TB
    CL(["Client"])

    subgraph L1["전송 · 인증"]
        GRPC["gRPC Server<br/><code>server/grpc.go</code>"]
        AUTH["AuthDispatchStreamInterceptor → AuthMiddleware<br/><code>middleware/auth_dispatch.go</code><br/><code>middleware/auth_middleware.go</code>"]
    end

    subgraph L2["진입"]
        H["SignalingHandler<br/><code>handler/signaling_handler.go</code>"]
        MAP["mapper<br/>domain ↔ proto"]
    end

    subgraph L3["유스케이스"]
        SVC["SignalingService<br/>PreSignaling · PostSignaling<br/>SendOffer · SignalAnswer · SignalCandidate<br/>GetChannelCallStartedAt"]
    end

    subgraph L4["시그널링 코어"]
        EV["SignalingEvent<br/>OnTrack · OnIceCandidate · SendOffer"]
        MGR[("SignalingManager<br/>채널별 shard")]
        WR["PeerConnectionWrapper<br/>Offer · Candidate · Err · done<br/>Negotiate · ApplyAnswer<br/><i>negotiationMu</i>"]
    end

    subgraph L5["외부"]
        PION["pion PeerConnection"]
        RDS[("Redis<br/>channel:N:voice")]
        API["user_store<br/>(내부 API)"]
    end

    CL --> GRPC --> AUTH --> H
    H <--> MAP
    H --> SVC
    SVC --> MGR
    SVC --> RDS
    SVC --> PION
    SVC -->|"콜백 등록"| EV
    PION -->|"콜백 발화"| EV
    EV --> MGR
    EV --> API
    EV -->|"Enqueue*"| WR
    WR -->|"채널 수신"| H
```

## 5. 서버가 들고 있는 상태

```mermaid
flowchart TB
    SM["SignalingManager<br/><i>mu (RWMutex)</i>"]
    SM --> SH1["shards[42] ChannelShard<br/><i>자체 mu (RWMutex)</i>"]
    SM --> SH2["shards[43] ChannelShard"]

    SH1 --> W["wrappers []*PeerConnectionWrapper"]
    SH1 --> T["tracks []*UserTrack"]
    SH1 --> CS["callStartedAt time.Time"]

    W --> W1["wrapper(user1/web-1)"]
    W --> W2["wrapper(user2/web-2)"]
    T --> T1["track(user1, audio)"]
    T --> T2["track(user2, audio)"]

    GET["Gets() · GetTracks()"] -.->|"항상 <b>복사본</b> 반환<br/>순회 중 변경돼도 race 없음"| SH1
```

상태가 프로세스 메모리에 있으므로 단일 인스턴스를 전제한다. 서버가 재시작되면 모든 통화와 `callStartedAt`이 사라진다.
수평 확장하려면 같은 채널을 같은 인스턴스로 보내는 라우팅이나 SFU 사이의 릴레이가 필요하다.

### 채널 shard

`SignalingManager`는 채널마다 `ChannelShard`를 하나 둔다. shard에는 세 가지가 있다.

- `wrappers`: 참가자 연결 목록이다. 스트림 하나가 wrapper 하나다.
- `tracks`: 참가자가 발행한 트랙 목록이다. offer 명단 스냅샷의 원천이다.
- `callStartedAt`: 통화 시작 시각이다. 참가자 수가 0에서 1이 될 때 기록하고, 마지막 참가자가 나가면 지운다.

shard는 내부 조회(`Gets`, `GetTracks`, `RemoveTrack`)만 해도 생기고, 마지막 참가자가 나간 뒤에도 되살아날 수 있다.
그래서 "shard 있음"을 "통화 중"으로 읽으면 안 된다. 생성·삭제 규칙은 [connection-lifecycle.md](connection-lifecycle.md#5-채널-상태shard의-생성과-삭제)에 있다.

### Redis presence

```mermaid
flowchart LR
    K["Hash<br/><code>channel:42:voice</code>"]
    K --> F1["field: web-1 → 1"]
    K --> F2["field: web-2 → 2"]

    P["PreSignaling"] -->|"HSET + EXPIRE 2m"| K
    PO["PostSignaling"] -->|"HDEL field"| K
```

입장하면 `channel:<id>:voice` Hash에 `deviceId → userId`를 넣고, 퇴장하면 그 field를 지운다.
이 저장소 안에서 이 키를 읽는 코드는 없다. 미디어 연결은 presence와 상관없이 동작한다.

⚠ TTL 2분은 신규 입장 때만 갱신된다. 2분 넘게 새 입장이 없으면 통화 중이어도 키 전체가 만료된다.

⚠ 퇴장할 때 `HDEL`이 실패할 수 있고, 입장할 때 `HSET` 에러는 버려진다. [connection-lifecycle.md](connection-lifecycle.md#3-종료)와 [이슈 #19](https://github.com/danmalgi-project/danmalgi/issues/19)에 있다.

## 6. 식별 축 3개

서버는 JWT의 `userId`와 `deviceId`를 세 군데에서 따로 쓴다. 새 클라이언트나 어댑터를 만들 때는 세 축을 함께 점검한다.

```mermaid
flowchart TB
    T["JWT claims<br/><b>userId</b> + <b>deviceId</b>"]

    T --> I1["① 신원 검증<br/>AuthMiddleware → GetUserByID"]
    T --> I2["② presence<br/>Redis HSET, field = deviceId"]
    T --> I3["③ 트랙 라우팅<br/>track.User.ID == wrapper.UserId"]

    I1 --> R1["<b>userId는 실존 유저</b>"]
    I2 --> R2["<b>deviceId는 연결별 유니크</b>"]
    I3 --> R3["<b>참가자별 userId 유니크</b>"]

    R1 -.->|"위반"| V1["연결 거부<br/>(Unauthenticated)"]
    R2 -.->|"위반"| V2["두 연결이 한 칸 공유<br/>→ 한쪽 종료가 상대 presence까지 삭제"]
    R3 -.->|"위반"| V3["서로의 트랙을<br/>자기 것으로 오인"]
```

1. `AuthMiddleware`가 토큰의 `userId`로 `GetUserByID`를 부른다. 없는 유저면 `Unauthenticated`로 연결을 거부한다([api-signaling.md](../architect/api-signaling.md#4-user_storegetusers가-유저를-돌려주지-않으면-연결을-거부한다)).
2. presence field가 `deviceId`다. ⚠ 서버는 유니크를 강제하지 않는다. 같은 `deviceId`로 두 연결이 붙으면 한쪽 퇴장이 상대의 presence까지 지운다.
3. 트랙 소유자를 `track.User.ID == wrapper.UserId`로 판정한다. 같은 `userId`로 두 연결이 붙으면 서로의 트랙을 자기 트랙으로 보고 받지 않는다. echo 방지, 명단 스냅샷, 트랙 제거가 모두 이 기준을 쓴다.

## 함께 볼 문서

- [connection-lifecycle.md](connection-lifecycle.md): 인증, 입장, 종료, shard 수명주기
- [track-fanout.md](track-fanout.md): 트랙 팬아웃, 스냅샷 계약, 재협상
- [api-signaling.md](../architect/api-signaling.md): api와의 계약 (JWT 공유, `GetUsers` 응답 형태, 채널 id)
- [backend/signaling/README.md](../../../backend/signaling/README.md): 환경 변수, 실행 방법
