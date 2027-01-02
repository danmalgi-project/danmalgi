# 트랙 팬아웃과 재협상

참가자가 보낸 오디오 트랙을 같은 채널의 다른 참가자 PeerConnection에 붙이고, 그때마다 재협상 offer를 보낸다.
offer에는 그 시점의 채널 명단 전체를 싣는다. 이 문서는 팬아웃, 명단 스냅샷 계약, 재협상 직렬화를 다룬다.

## 1. 트랙 발행과 팬아웃

```mermaid
sequenceDiagram
    autonumber
    participant A as Client A
    participant PA as PC(A)
    participant EV as SignalingEvent
    participant MGR as Manager
    participant API as user_store
    participant PB as PC(B)
    participant B as Client B

    A->>PA: RTP 송신 시작
    PA->>EV: <b>OnTrack</b>(TrackRemote)
    EV->>EV: NewTrackLocalStaticRTP<br/>id=원본 트랙 ID · streamID=userId
    EV->>API: GetUserByID(A.userId)
    API-->>EV: User

    par ① 팬아웃 등록 (go addTrack)
        EV->>MGR: AddTrack(channelId, track)
        EV->>MGR: GetTracks · Gets(channelId)
        loop 채널의 모든 wrapper
            EV->>EV: attachedTrackIDs<br/>= receivers ∪ senders
            EV->>EV: 붙지 않은 트랙 중 자기 트랙 skip (echo 방지)
            EV->>PB: AddTransceiverFromTrack(track, <b>sendonly</b>)
            EV->>PB: go SendOffer(wrapper)<br/>(m-line이 늘어난 wrapper만)
            EV->>MGR: GetTracks → 전송 직전 명단 재계산
            PB-->>B: Response{ offer + joined_user_tracks }
            B->>PB: Request{ answer }
        end
    and ② RTP 중계 (go writeStream)
        loop 트랙이 살아있는 동안
            PA->>EV: TrackRemote.Read(rtpBuf)
            EV->>PB: TrackLocal.Write(rtpBuf)
            PB-->>B: SRTP
        end
    end
```

`OnTrack`은 트랙마다 `TrackLocalStaticRTP` 하나를 만든다. 다른 참가자의 PeerConnection에는 이 로컬 트랙을 sendonly로 붙이고, `writeStream`이 받은 RTP를 그대로 써 넣는다.

### 자기 목소리가 되돌아오지 않는 이유

필터가 두 겹이다. 집합 연산(`filterUnattachedTracks`)이 중복 부착을 막고, 그 안쪽의 소유자 검사가 echo를 막는다.

```mermaid
flowchart TB
    T["채널 트랙 목록<br/>{ trackA, trackB, trackC }"]

    subgraph WA["wrapper A 순회"]
        AA["attached(A)<br/>= <b>receivers</b>{trackA} ∪ senders{trackB, trackC}"]
        FA["filterUnattached<br/>→ <b>{ } 비어있음</b>"]
        RA["len(added)==0<br/>→ SendOffer 안 함"]
        AA --> FA --> RA
    end

    subgraph WB["wrapper B 순회"]
        AB["attached(B)<br/>= receivers{trackB} ∪ senders{trackC}"]
        FB["filterUnattached<br/>→ <b>{ trackA }</b>"]
        EB["track.User.ID == wrapper.UserId ?<br/>→ 아니오"]
        RB["AddTransceiver + go SendOffer"]
        AB --> FB --> EB --> RB
    end

    T --> AA
    T --> AB
```

A가 올린 트랙은 A의 PeerConnection에 receiver로 잡혀 있어서 집합 연산에서 빠진다. 같은 집합 연산이 이미 붙은 트랙을 다시 붙이지 않게 막는다.

echo 필터는 wrapper 단위가 아니라 트랙 단위로 건다. receiver에 트랙이 붙기 전 타이밍에는 자기 트랙이 "새 트랙"으로 보여 집합 연산만으로는 되돌아간다.
그래서 `newTracks` 루프 안에 `newTrack.User.ID == wrapper.UserId` 검사가 따로 있다. 명단 스냅샷의 자기 제외(`snapshotForWrapper`)와 같은 기준이다.

바깥 wrapper 순회에서 자기 wrapper를 통째로 건너뛰면 안 된다. `AddTransceiverFromTrack`이 이 순회 안에서 돌기 때문에, 신규 입장자가 기존 트랙을 받을 기회가 사라져 아무 소리도 들리지 않게 된다.

### 기존 트랙은 누군가 트랙을 켤 때만 붙는다

`addTrack`은 방금 생긴 트랙만 붙이지 않는다. 채널의 모든 트랙 중 그 wrapper에 아직 붙지 않은 트랙을 모두 붙인다. 신규 입장자는 이때 기존 참가자의 트랙을 받는다.

⚠ 신규 입장자의 첫 offer에는 recvonly 오디오 m-line 하나만 있다. 명단에는 기존 참가자가 있지만 그 트랙의 m-line은 없다.
기존 트랙은 채널의 누군가가 새 트랙을 발행해 `addTrack`이 돌 때 붙는다. 신규 입장자 자신도 그 누군가가 될 수 있다. 신규 입장자의 오디오 RTP가 서버에 도착하면 자기 `OnTrack`이 기존 트랙을 붙인다.
신규 입장자가 오디오를 보내지 않고 다른 참가자도 새 트랙을 켜지 않으면, 명단에 이름은 보이는데 소리는 오지 않는다.
같은 상태에서는 퇴장 offer도 받지 못한다. `removeTrack`이 sender를 뗀 wrapper에만 offer를 보내기 때문이다. 그래서 다음 offer를 받을 때까지 명단에 퇴장자가 남는다.
입장 시점에 기존 트랙을 붙이는 팬아웃은 구현되지 않았다. 클라이언트는 `track_id`에 맞는 m-line이 있다고 가정하고 렌더링하면 안 된다.

## 2. offer에 실리는 트랙 정보

```mermaid
flowchart LR
    OF["Offer"] --> SDP["sdp<br/>{ sdp_type, sdp_data }"]
    OF --> JUT["joined_user_tracks<br/><b>전송 시점 채널 전체 명단</b><br/>(자기 제외 · replace 계약)"]
    JUT --> UT["UserTrack"]
    UT --> U["user<br/>id · name · email · tag<br/>status · profile_image_url"]
    UT --> TID["track_id<br/>= TrackLocal.ID()<br/>(SDP 트랙 ID와 일치)"]
    UT --> TT["track_type"]
```

명단에 오르는 단위는 참가자가 아니라 트랙이다. 트랙을 발행하지 않은 참가자는 명단에 없다.

⚠ `track_type`에는 pion `t.Kind()` 값(audio=1, video=2)이 그대로 들어간다. proto enum은 `AUDIO`=0, `CAM_AUDIO`=1, `CAM_VIDEO`=2라서 한 칸 어긋난다. 지금 오디오 트랙은 `CAM_AUDIO`로 나가고 `AUDIO`는 쓰이지 않는다. 캠과 화면 공유를 구분해야 하면 이 매핑부터 고친다.

## 3. 명단은 델타가 아니라 스냅샷이다

`joined_user_tracks`는 매 offer마다 받는 사람을 뺀 채널 명단 전체다. 클라이언트는 받을 때마다 목록을 통째로 교체해야 한다. 누적하면 퇴장자가 남는다.

명단은 호출자가 넘기지 않는다. `SendOffer`가 `Negotiate` 임계구역 안에서 `GetTracks`로 매니저의 현재 트랙을 다시 읽어 만든다.
그래서 offer 하나가 미뤄지거나 버려져도 다음에 성공하는 offer가 전체 명단을 싣고 상태를 되돌린다.
"이번에 바뀐 것"만 싣는 델타로 바꾸면 offer 하나를 잃을 때 그 참가자가 영구히 빠진다. 퇴장도 표현할 수 없다.

명단이 비어도 필드를 채워 보낸다. mapper는 `joined_user_tracks`를 항상 non-nil로 만든다. 빈 목록과 필드 부재가 구분되지 않으면 "마지막 참가자가 나갔다"를 전달할 수 없다.

## 4. 재협상 트리거

```mermaid
flowchart LR
    E1["연결 직후<br/>(초기 offer)"] --> SO["<b>SendOffer</b>"]
    E2["누가 트랙을 켬<br/>(OnTrack → addTrack)<br/>m-line이 늘어난 wrapper만"] --> SO
    E3["누구 트랙이 끊김<br/>(Read·Write 에러 → removeTrack)<br/>sender를 뗀 wrapper만"] --> SO
    E4["미뤄진 재협상<br/>(answer 적용 시 pending)"] --> SO
    SO --> OF(["Response{ offer }"]) --> CA(["Request{ answer }"])

    SO -.->|"항상"| J1["joined_user_tracks<br/><b>전송 시점 명단 스냅샷</b>"]
```

트리거가 무엇이든 offer에는 언제나 전체 명단이 실린다. 추가일 때와 제거일 때를 나누는 분기는 없다.

### 트랙이 끊길 때

```mermaid
sequenceDiagram
    autonumber
    participant A as Client A
    participant EV as SignalingEvent
    participant MGR as Manager
    participant PB as PC(B)
    participant B as Client B

    A--xEV: RTP 중단 → TrackRemote.Read 에러
    EV->>EV: writeStream 종료 → defer removeTrack
    EV->>MGR: ① RemoveTrack (먼저)
    EV->>MGR: Gets(channelId)
    loop 소유자(track.User.ID == wrapper.UserId) 제외
        EV->>PB: ② RemoveTrack(sender)
        EV->>PB: ③ go SendOffer(wrapper)
        PB-->>B: Response{ offer + 퇴장자 빠진 명단 }
        B->>PB: Request{ answer }
    end
```

`writeStream`은 `Read`나 `Write`가 에러를 내면 끝나고, `defer`로 `removeTrack`을 부른다. 스트림이 끝나 `PeerConnection.Close()`가 불려도 같은 경로를 탄다.

`removeTrack`의 순서는 계약의 일부다. 매니저에서 먼저 지워야(①) 이후 `SendOffer`가 뜨는 스냅샷에서 퇴장자가 빠진다. 매니저 제거를 `defer`로 미루거나 뒤로 옮기면 퇴장자가 명단에 남는다.

## 5. glare와 wrapper 단위 직렬화

여러 참가자가 동시에 들어오면 `addTrack`이 wrapper마다 `go SendOffer`를 띄운다. 그 PeerConnection이 아직 `have-local-offer` 상태면 pion은 두 번째 offer를 거부한다.
서버는 이 경우 offer를 미루고, answer가 도착하면 다시 보낸다.

```mermaid
sequenceDiagram
    autonumber
    participant F as 팬아웃 goroutine
    participant W as wrapper<br/>(negotiationMu)
    participant P as pion PC
    participant C as Client

    F->>W: Negotiate(prepare)
    W->>P: SignalingState() = <b>stable</b>
    W->>P: CreateOffer · SetLocalDescription
    W-->>F: sent = true
    F->>C: EnqueueOffer (<b>락 밖</b>)
    Note over P: 상태 = have-local-offer

    rect rgb(55,45,30)
    Note over F,P: 이때 새 참가자 입장 → 두 번째 SendOffer
    F->>W: Negotiate(prepare)
    W->>P: SignalingState() = <b>have-local-offer</b>
    W->>W: pendingNegotiation = true
    W-->>F: sent = false (에러 아님, 버려도 안전)
    end

    C->>W: answer 도착 → ApplyAnswer
    W->>P: SetRemoteDescription → stable
    W->>W: pending 소비 (true → false)
    W-->>F: pending = true
    Note over F: SignalAnswer가 go SendOffer로 <b>재개</b><br/>→ 이번엔 완전한 명단을 싣는다
```

| 규칙 | 이유 |
| --- | --- |
| offer를 만드는 경로는 `PeerConnection`을 직접 만지지 않고 `Negotiate`와 `ApplyAnswer`를 거친다 | 상태 확인, offer 생성, pending 처리가 이 두 함수에만 있다 |
| `Negotiate`(상태 확인 + `CreateOffer` + `SetLocalDescription`)와 `ApplyAnswer`(`SetRemoteDescription` + pending 소비)는 같은 `negotiationMu`를 쓴다 | 한쪽이 락 밖이면 lost-wakeup이 생긴다. `ApplyAnswer`가 pending을 소비한 직후 `Negotiate`가 non-stable을 보고 pending을 다시 세우면, 깨울 answer가 다시 오지 않는다. 그 참가자의 명단 갱신이 에러도 로그도 없이 멈춘다 |
| `Enqueue*`는 `Negotiate`가 반환한 뒤 락 밖에서 부른다 | `Offer` 채널은 버퍼가 없다. 락을 쥔 채 보내면 그 wrapper의 재협상 전체가 클라이언트 읽기 속도에 묶인다 |
| 미뤄진 offer는 버린다. pending은 카운터가 아니라 `bool`이다 | 스냅샷 계약 덕분에 다음 offer가 전체 명단을 싣는다. 몇 번 미뤄졌는지는 필요 없다 |
| `ApplyAnswer`가 실패하면 pending을 건드리지 않는다 | 미뤄진 재협상을 잃지 않으려는 것이다 |
| 재개는 `go SendOffer`로 한다 | 호출자가 handler의 recv goroutine이다. 인라인으로 돌리면 `EnqueueOffer`가 막히는 동안 클라이언트 요청 처리가 멈춘다 |

## 6. 클라이언트가 지킬 것

```mermaid
stateDiagram-v2
    state "스트림 개시" as OPEN
    state "offer 대기" as WAIT
    state "answer 전송" as ANS
    state "ICE 협상 중" as ICE
    state "연결됨" as CONN

    [*] --> OPEN: md(authorization, channel_id)
    OPEN --> WAIT
    WAIT --> ANS: offer 수신 → setRemote → createAnswer → setLocal
    ANS --> ICE
    ICE --> CONN: ICE ✓ DTLS ✓

    CONN --> ANS: 재협상 offer (트랙 추가/제거)
    CONN --> CONN: candidate 송수신

    CONN --> [*]: 스트림 종료
    ICE --> [*]: 실패

    note right of ANS
        offer는 연결 중 여러 번 온다.
        매번 처리해야 한다.
    end note
```

- `authorization: Bearer <JWT>`와 `channel_id` 메타데이터로 스트림을 연다. `channel_id`는 양의 정수여야 하고, 아니면 `InvalidArgument`로 거절된다.
- offer를 받으면 `setRemoteDescription` → `createAnswer` → `setLocalDescription` → answer 전송을 한다. offer는 연결 중 여러 번 온다.
- 로컬 candidate가 생기면 바로 보내고, 서버 candidate를 받으면 바로 `addIceCandidate`한다.
- `joined_user_tracks`를 받을 때마다 참가자 목록을 통째로 교체한다. 누적하면 퇴장자가 남는다.
- 빈 목록은 "아무도 없음"이라는 유효한 상태다. 무시하면 마지막 참가자가 사라지지 않는다.
- offer를 직접 만들지 않는다. 마이크를 나중에 켜도 서버가 재협상을 시작한다.

로컬에서 브라우저로 확인하는 방법은 [`tools/webrtc-adapter/README.md`](../../../backend/signaling/tools/webrtc-adapter/README.md)에 있다.

> ⚠ 어댑터 웹 페이지(`index.html`)에서 connect를 다시 누르면 이전 `RTCPeerConnection`과 이벤트 리스너를 정리하지 않아 리소스가 쌓인다. 동작은 유지된다.
>
> ⚠ run 스크립트는 서버와 어댑터에 같은 `JWT_SECRET`을 넣고 `cmd/e2e-probe`도 있지만, 로컬 api·Redis를 띄운 상태에서 end-to-end로 확인한 기록은 없다.

## 함께 볼 문서

- [overview.md](overview.md): 구조, RPC, 서버 상태, 식별 축
- [connection-lifecycle.md](connection-lifecycle.md): 인증, 입장, 종료, shard 수명주기
- [api-signaling.md](../architect/api-signaling.md): api와의 계약
