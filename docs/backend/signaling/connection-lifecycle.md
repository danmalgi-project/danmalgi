# 연결 수명주기

`Signaling` 스트림 하나가 열려서 닫힐 때까지 서버가 하는 일을 다룬다.
인증과 입장, 핸들러 goroutine, 종료 경로, wrapper 채널 규칙, 채널 shard의 생성과 삭제를 차례로 설명한다.

## 1. 연결 수립

```mermaid
sequenceDiagram
    autonumber
    participant C as Client
    participant I as AuthDispatchStreamInterceptor<br/>→ AuthMiddleware
    participant H as Handler
    participant S as SignalingService
    participant P as pion PC
    participant R as Redis

    rect rgb(30,45,65)
    Note over C,I: 인증
    C->>I: Signaling() 개시<br/>md: authorization, channel_id
    I->>I: token.Validate → userId, deviceId
    I->>I: GetUserByID(userId)
    I-->>H: ctx { UID, DID, USER }
    end

    rect rgb(30,55,45)
    Note over H,R: PreSignaling
    H->>H: channel_id 파싱
    H->>S: PreSignaling(userId, channelId, deviceId)
    S->>P: NewPeerConnection<br/>STUN · NAT1To1 · UDP 49000-49010
    S->>P: AddTransceiver(audio, <b>recvonly</b>)
    S->>P: OnICECandidate · OnTrack 등록
    S->>S: Manager.Save(channelId, wrapper)
    S->>R: HSET channel:N:voice [deviceId]=userId<br/>EXPIRE 2m (에러 무시)
    S-->>H: wrapper
    end

    rect rgb(55,45,30)
    Note over C,P: 협상
    H->>H: defer PostSignaling<br/>recv · send goroutine 기동
    H->>S: SendOffer(wrapper)
    S->>P: Negotiate: CreateOffer · SetLocalDescription
    S->>S: GetTracks → 명단 스냅샷 (자기 제외)
    H-->>C: Response{ offer + joined_user_tracks }
    C->>C: setRemoteDescription → createAnswer
    C->>H: Request{ answer }
    H->>S: SignalAnswer → ApplyAnswer<br/>(SetRemoteDescription + pending 확인)
    end

    par trickle ICE
        P-->>H: OnICECandidate
        H-->>C: Response{ candidate }
    and
        C->>H: Request{ candidate }
        H->>S: SignalCandidate → AddICECandidate
    end

    Note over C,P: ICE → DTLS → SRTP 흐름 시작
```

인증은 `AuthDispatchStreamInterceptor`가 메서드 이름으로 분기해 `AuthMiddleware`를 부른다. `AuthMiddleware`는 토큰을 검증하고 `GetUserByID`로 유저를 확인한다. 유저가 없으면 `Unauthenticated`로 거부한다([api-signaling.md](../architect/api-signaling.md#4-user_storegetusers가-유저를-돌려주지-않으면-연결을-거부한다)).

⚠ 분기에 `chat_store.v1.ChatStoreService/` 경로(서비스 JWT)가 남아 있다. chat에서 복사해 온 것이고, signaling에는 그 서비스가 없어 쓰이지 않는다.
`GetChannelCallStartedAt`도 unary 쪽 같은 경로(`AuthDispatchUnaryInterceptor` → `AuthMiddleware`)를 거친다.

첫 offer가 실패하면 클라이언트는 아무것도 받지 못하므로 핸들러가 스트림을 끝낸다. 이때도 `PostSignaling`은 돈다.

⚠ 핸들러는 `channel_id` 메타데이터가 있는지 확인하지 않고 첫 값을 읽는다. 메타데이터가 없으면 index out of range 패닉이 나고, recovery 인터셉터가 `Internal`로 바꾼다. 숫자가 아니면 `ParseInt` 에러를 그대로 돌려줘 클라이언트는 `Unknown`을 받는다. 0 이하 값도 거르지 않는다. [이슈 #18](https://github.com/danmalgi-project/danmalgi/issues/18)

### 첫 offer의 모양

```mermaid
flowchart LR
    O["초기 offer"] --> M1["m=audio<br/><b>recvonly</b><br/>(서버가 당신 오디오를 받겠다)"]
    O --> JT["joined_user_tracks<br/>= <b>전송 시점 채널 명단</b><br/>(자기 제외 · 아무도 없으면 <b>빈 목록</b>)"]
```

이미 트랙을 발행 중인 참가자가 있으면 첫 offer의 명단에 그대로 실린다.
아무도 없으면 필드를 빼지 않고 빈 목록을 보낸다. 그래야 "마지막 한 명이 나갔다"를 표현할 수 있다.

⚠ 첫 offer에는 기존 참가자 트랙의 m-line이 없다. 명단에 이름은 있어도 소리는 아직 오지 않는다. 기존 트랙이 언제 붙는지는 [track-fanout.md](track-fanout.md#기존-트랙은-누군가-트랙을-켤-때만-붙는다)에 있다.

## 2. 핸들러 goroutine 3개

```mermaid
flowchart TB
    subgraph ST["Signaling 스트림 1개"]
        direction TB

        subgraph RG["recv goroutine"]
            R1["stream.Recv() 루프"]
        end

        subgraph SG["send goroutine"]
            S1["select on wrapper 채널 · ctx.Done"]
        end

        subgraph MG["handler 본체"]
            M1["select ctx.Done / done"]
        end
    end

    R1 -->|"answer"| A1["SignalAnswer<br/>ApplyAnswer<br/>pending이면 go SendOffer"]
    R1 -->|"candidate"| A2["SignalCandidate<br/>AddICECandidate"]
    A1 & A2 -->|"처리 에러"| A3["EnqueueErr 후 종료"]
    R1 -->|"io.EOF"| E1["그냥 종료<br/>(아무것도 보내지 않음)"]
    R1 -->|"그 밖의 Recv 에러"| E2["continue<br/>(무시하고 다시 Recv)"]

    WO(["wrapper.Offer"]) --> S1
    WC(["wrapper.Candidate"]) --> S1
    WE(["wrapper.Err"]) --> S1

    S1 -->|"offer / candidate"| OUT(["stream.Send → Client"])
    OUT -->|"Send 실패"| SE["EnqueueErr<br/>(Err를 읽는 쪽이 자기 자신이라<br/>wrapper.Close까지 막힘)"]
    S1 -->|"err"| DN(["done ← err"]) --> M1

    CTX(["ctx.Done()"]) --> M1
    M1 --> RET["return → <b>defer PostSignaling</b>"]
```

- recv goroutine은 클라이언트 요청을 처리한다. answer나 candidate 처리가 실패하면 `EnqueueErr`로 에러를 넘기고 끝난다.
- send goroutine은 wrapper 채널 세 개를 읽어 클라이언트로 보낸다. `Err`에서 에러를 받으면 `done`으로 넘기고 끝난다.
- handler 본체는 `ctx.Done`이나 `done`만 기다린다. 둘 중 하나가 오면 반환하고, `defer`로 `PostSignaling`이 돈다.

## 3. 종료

### 스트림이 끝나는 경로

`PostSignaling`은 handler 본체가 반환할 때만 돈다. 지금 코드에서 각 사건이 어디로 가는지는 다음과 같다.

```mermaid
flowchart LR
    T1["ctx 취소<br/>(연결 끊김, 클라이언트 취소)"] --> RET
    T2["내부 처리 에러<br/>(EnqueueErr → send goroutine → done)"] --> RET
    T3["초기 SendOffer 실패"] --> RET
    RET{{"handler return"}} --> PS["defer PostSignaling"]
    PS --> P1["① Redis HDEL"] --> P2["② Manager.Delete<br/>(마지막이면 shard 삭제)"] --> P3["③ PeerConnection.Close()"] --> P4["④ wrapper.Close()<br/>close(done)"]

    X1["클라이언트 half-close<br/>(io.EOF)"] -.->|"recv goroutine만 종료"| WAIT["handler 계속 대기"]
    X2["EOF가 아닌 Recv 에러"] -.->|"continue"| WAIT2["무시하고 다시 Recv"]
    X3["stream.Send 실패"] -.->|"EnqueueErr가 자기 채널에서 막힘"| WAIT
    WAIT -.->|"ctx 취소를 기다림"| T1
```

| 사건 | 지금 동작 |
| --- | --- |
| ctx 취소 | handler가 반환하고 `PostSignaling`이 돈다. ctx가 이미 취소된 상태라 `HDEL`이 실패한다. |
| answer·candidate 처리 실패, `OnTrack` 에러 | `EnqueueErr` → send goroutine → `done` → 반환. ctx가 살아 있어 `HDEL`도 성공한다. |
| 초기 `SendOffer` 실패 | 바로 반환하고 `PostSignaling`이 돈다. |
| 클라이언트 half-close (`io.EOF`) | recv goroutine만 끝나고 `done`에 아무것도 보내지 않는다. 정리는 ctx가 취소될 때까지 미뤄진다. |
| EOF가 아닌 Recv 에러 | 로그 없이 `continue`로 다시 `Recv`를 부른다. |
| `stream.Send` 실패 | send goroutine이 `EnqueueErr`를 부른다. `Err`를 읽는 쪽이 그 goroutine 자신이라 `wrapper.Close` 전에는 풀리지 않는다. 에러는 `done`으로 가지 않는다. |

⚠ half-close, Send 실패, 취소된 ctx의 `HDEL`은 모두 정리가 늦거나 빠지는 경로다. go-redis v9는 취소된 ctx를 받으면 커넥션 풀에서 바로 `ctx.Err()`를 돌려주므로 `HDEL`은 Redis에 닿지 않는다(라이브러리 소스 `internal/pool/pool.go`의 `waitTurn`으로 확인). `PostSignaling`은 `HDEL` 결과도 보지 않는다. 자세한 내용과 해결 방향은 [이슈 #19](https://github.com/danmalgi-project/danmalgi/issues/19)에 있다.

### PostSignaling이 하는 일

순서대로 네 가지를 한다.

1. Redis presence에서 자기 `deviceId` field를 지운다.
2. `Manager.Delete`로 shard에서 wrapper를 뺀다. 마지막 참가자면 shard를 map에서 지운다.
3. `PeerConnection.Close()`를 부른다. 이 참가자가 발행하던 트랙의 `TrackRemote.Read`가 에러를 내고, `writeStream`이 끝나며 `removeTrack`이 돈다. 남은 참가자는 퇴장자가 빠진 명단으로 offer를 받는다([track-fanout.md](track-fanout.md#트랙이-끊길-때)).
4. `wrapper.Close()`로 `done`을 닫는다. 이후 모든 `Enqueue*`는 `false`를 돌려주고 값을 버린다.

3번의 `removeTrack`은 2번 뒤에 돌기 때문에, 마지막 참가자였다면 지운 shard를 다시 만든다. [5절](#5-채널-상태shard의-생성과-삭제)에 있다.

## 4. wrapper 채널은 여러 goroutine이 보낸다

`PeerConnectionWrapper`의 `Offer`, `Candidate`, `Err`는 버퍼 없는 채널이다. 읽는 쪽은 send goroutine 하나이고, 보내는 쪽은 여럿이다.

| 채널 | 보내는 곳 |
| --- | --- |
| `Offer` | `SendOffer` (초기 offer, `addTrack`, `removeTrack`, answer 뒤 재개) |
| `Candidate` | pion `OnICECandidate` 콜백 |
| `Err` | recv goroutine, `OnTrack`, send goroutine의 Send 실패 |

```mermaid
flowchart LR
    subgraph SND["다중 sender (동시 send)"]
        S1["OnICECandidate<br/>(pion 콜백)"]
        S2["SendOffer"]
        S3["recv goroutine · OnTrack 에러"]
    end

    S1 & S2 & S3 ==>|"<b>Enqueue*()</b>"| SEL{"select<br/>ch ← v<br/>/<br/>← done"}

    SEL -->|"열림"| CH(["wrapper 채널"]) --> RCV["send goroutine<br/>stream.Send"]
    SEL -->|"done 닫힘"| DR["false 반환<br/>값을 버림 (panic 없음, 누수 없음)"]

    CLS["wrapper.Close()<br/>close(done)<br/><i>sync.Once</i>"] -.-> SEL

    BAD["금지: close(Offer/Candidate/Err)<br/>= send on closed channel panic<br/>= 별도 goroutine이라 recovery도 못 잡음<br/>= <b>프로세스 전체 종료</b>"]
```

두 규칙을 지킨다. 새 채널이나 새 send 지점을 추가할 때도 같다.

1. 데이터 채널을 close하지 않는다. 종료는 `wrapper.Close()`(= `close(done)`)로만 알린다. 여러 goroutine이 보내는 채널을 닫으면, 닫은 뒤에 다른 goroutine이 보낼 때 `send on closed channel` panic이 난다. 이 panic은 pion 콜백이나 별도 goroutine에서 나서 gRPC recovery 인터셉터가 잡지 못하고 프로세스가 죽는다.
2. 채널에 직접 `ch <-` 하지 않는다. `EnqueueOffer`, `EnqueueCandidate`, `EnqueueErr`만 쓴다. 이 메서드들은 `select { case ch <- v: case <-done: }`로 보내므로, wrapper가 닫힌 뒤의 send는 panic 없이 버려지고 읽는 쪽이 사라진 뒤 막힌 goroutine도 풀린다.

## 5. 채널 상태(shard)의 생성과 삭제

### shard는 내부 조회만 해도 생긴다

`SignalingManager.getOrCreateShard`는 shard가 없으면 새로 만든다.
`Save`뿐 아니라 `Delete`, `Gets`, `GetTracks`, `AddTrack`, `RemoveTrack`도 이 함수를 쓴다.

shard를 map에서 지우는 곳은 `Delete` 하나다. 마지막 wrapper가 빠질 때 `callStartedAt`을 0으로 돌리고 map에서 지운다.

### 마지막 참가자가 나간 뒤 빈 shard가 되살아난다

마지막 참가자의 `PostSignaling`은 `Delete`로 shard를 지운 뒤 `PeerConnection.Close()`를 부른다.
그 참가자가 트랙을 발행하고 있었다면 `writeStream`이 끝나며 `removeTrack`이 `RemoveTrack`과 `Gets`를 부르고, 둘 다 빈 shard를 다시 만든다.
되살아난 빈 shard를 회수하는 코드는 없다. 다음 입장 때 `Save`가 그 shard를 그대로 쓴다.

### 그래서 지킬 규칙

1. 외부 입력(`channel_id`)으로 조회하는 새 경로는 `getOrCreateShard`를 쓰지 않는다. 임의의 ID 조회마다 shard가 쌓여 `shards` map이 계속 커진다. `s.mu.RLock()`으로 map을 직접 보고, 없으면 "값 없음"을 돌려주는 읽기 전용 접근자를 만든다. `GetCallStartedAt`이 그 예다.
2. `callStartedAt` 같은 세션 시작 값은 shard 생성 시점이 아니라 참가자 수가 0에서 1이 되는 시점에 기록한다. shard는 내부 조회로도 생기므로 "shard가 생겼다"가 "통화가 시작됐다"를 뜻하지 않는다. `Save`가 `len(shard.wrappers) == 0` 판정과 대입을 같은 `shard.mu.Lock()` 안에서 한다.
3. "shard 있음"을 "통화 중"으로 읽지 않는다. 참가자 수로 판정한다. `GetCallStartedAt`의 `len(shard.wrappers) == 0` 가드가 없으면, 되살아난 빈 shard의 0 시각(`0001-01-01T00:00:00Z`)을 통화 시작 시각으로 돌려준다. 에러도 로그도 남지 않는다. 이 가드를 지우려면 먼저 부활 경로가 없어졌음을 보여야 한다.
4. `s.mu`를 쥔 채 `shard.mu`를 잡지 않는다. 지금 두 락을 겹쳐 잡는 곳은 `Delete` 하나이고, `shard.mu`를 쥔 채 `s.mu`를 잡는다. 다른 경로는 `s.mu`를 놓은 뒤 `shard.mu`를 잡는다. 반대 순서로 잡는 코드가 생기면 교착한다.

⚠ 마지막 참가자의 퇴장과 새 참가자의 입장이 겹치면, 새 참가자가 map에서 떨어진 shard에 들어갈 수 있다. `Save`는 `getOrCreateShard`로 shard를 받은 뒤 `shard.mu`를 잡는다. 그 사이에 `Delete`가 같은 shard에서 마지막 wrapper를 빼고 map에서 지우면, `Save`는 떨어진 shard에 wrapper를 넣는다. 이후 들어온 참가자는 새 shard로 가므로, 떨어진 참가자는 그들의 트랙을 받지 못하고 `GetChannelCallStartedAt`도 그 참가자를 세지 않는다. 코드를 읽어 확인했고 재현하지는 않았다([이슈 #19](https://github.com/danmalgi-project/danmalgi/issues/19)).

## 함께 볼 문서

- [overview.md](overview.md): 구조, RPC, 서버 상태, 식별 축
- [track-fanout.md](track-fanout.md): 트랙 팬아웃, 스냅샷 계약, 재협상
- [이슈 #19: 스트림 종료 정리](https://github.com/danmalgi-project/danmalgi/issues/19)
