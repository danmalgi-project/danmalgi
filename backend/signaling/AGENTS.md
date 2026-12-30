# backend/signaling

Go WebRTC 시그널링 서버 (gRPC 양방향 스트림, pion/webrtc).
저장소 공통 규칙(브랜치, 커밋, 테스트, 시크릿, Windows/CRLF)은 루트 `AGENTS.md` 를 따른다.

## 명령

이 디렉터리(`backend/signaling`)에서 실행한다.

| 명령 | 용도 |
|---|---|
| `go build ./...` | 빌드 |
| `go test ./...` | 테스트 (`-race` 는 Windows 에서 PowerShell 로) |
| `go vet ./...` | 정적 검사 |
| `../scripts/gen-proto.sh signaling` | proto → `pkg/gen` 재생성 (`--check` 로 어긋남만 확인) |

# 프로젝트 규칙 및 함정

## 보조 도구(`tools/`) — gRPC 계약 소비

- **proto 단일 소스:** 서버의 gRPC 계약을 소비하는 보조 도구·모듈은 자체 proto 사본을 두지 않고 프로젝트 `pkg/gen`만 참조한다. 사본을 두면 서버 계약과 어긋나 연결 자체가 불가능해진다(경계면은 항상 서버 계약 단일 소스에 정렬).
- **워크스페이스 참조:** 보조 도구를 별도 Go 모듈로 둘 때는 `go.work`의 `use`에 서버 모듈 루트(`backend/signaling`)를 포함해 `pkg/gen`을 참조하고, 메인 모듈에 대한 explicit `require`는 추가하지 않는다. 현재 툴체인에서는 require를 추가하거나 `go mod tidy`를 실행하면 워크스페이스 멤버에 대한 원격 조회가 시도돼 빌드가 깨진다 — 이런 모듈은 `go mod tidy` 대신 `go build`/`go vet`/`go test`로만 검증한다.

## 보조 도구(`tools/`) — 서버 신원·인증 경계

- **식별 축(identity axis) 정렬:** 서버는 세 개의 독립된 식별 축을 쓰며, signaling 연결을 여는 어댑터/클라이언트 도구는 셋을 함께 맞춰야 한다 — (1) **신원 검증**: `AuthMiddleware`가 토큰의 `userId`로 `GetUserByID`를 호출하므로 userId는 **반드시 실존 유저**여야 한다(없으면 연결 거부). (2) **presence**: Redis 해시 `channel:%d:voice`에 **field=deviceId**로 저장되므로 두 연결의 deviceId가 같으면 presence가 한 칸으로 충돌하고 한쪽 종료가 상대 presence까지 삭제한다 → deviceId는 **연결별 유니크**. (3) **track 라우팅**: `track.User.ID == wrapper.UserId`로 소유자를 판정하므로 같은 userId 두 연결은 서로의 트랙을 자기 것으로 오인한다 → 참가자별 **userId 유니크**. ⇒ 새 클라이언트 경로를 만들 때 userId(실존·유니크)·deviceId(유니크, 예 `web-<userId>`) 세 축을 한꺼번에 점검한다.
- **`token.Generate`의 env 의존:** `pkg/util/token`의 `Generate`/`Validate`는 호출 시점에 `os.Getenv("JWT_SECRET")`을 읽는다. 이 함수를 쓰는 도구는 서명·검증 이전에 JWT_SECRET이 **프로세스 env에 존재**해야 하며, 플래그(`--jwt-secret`)로 받은 값은 `main()` 초입에서 `os.Setenv("JWT_SECRET", ...)`로 정규화한다(안 하면 빈 시크릿으로 서명돼 서버 검증만 조용히 실패). 서명 시점(연결 핸들러)이 항상 정규화 이후임을 보장할 것.
- **run 스크립트 env 주입 루프의 drift:** `run.sh`/`run.ps1`은 명시된 키 집합만 어댑터 프로세스에 주입한다(`run.sh`의 `GRPC_ADDR LISTEN_ADDR CHANNEL_ID JWT_TOKEN TLS_CERT TLS_KEY` 루프). 어댑터가 새 env(예: JWT_SECRET)에 의존하게 되면 이 루프나 별도 `export`도 함께 갱신해야 한다 — 안 그러면 수동 실행은 되는데 스크립트 기동만 조용히 실패한다. 값의 **권위 소스는 서버 `.env`**로 두고 거기서 읽어 주입해 drift를 막는다.

## signaling 채널 수명주기 — 다중 sender 채널

- **소유자가 데이터 채널을 close하지 않는다.** `PeerConnectionWrapper`의 `Offer`/`Candidate`/`Err`는 여러 goroutine(Pion 콜백·handler·usecase)이 동시에 send하는 채널이다. Go 관례상 다중 sender 채널을 receiver/소유자가 close하면, close 이후 다른 goroutine의 send가 `send on closed channel` panic을 낸다 — 이 panic은 별도 goroutine에서 터져 gRPC recovery interceptor로도 못 잡고 **프로세스 전체를 죽인다.** 수명주기 종료는 데이터 채널 close가 아니라 `wrapper.Close()`(= `close(done)`)로만 신호한다.
- **send는 반드시 `EnqueueOffer`/`EnqueueCandidate`/`EnqueueErr`를 쓰고 직접 `ch <-` 를 쓰지 않는다.** 이 메서드들이 `select { case ch <- v: case <-done: }`로 감싸 close 이후 send를 panic 없이 drop하고(반환 `false`), receiver 소멸 후 blocking send의 goroutine 누수도 막는다. 새 send 지점이나 새 채널을 추가할 때도 동일 규칙을 적용한다(원리: 다중 concurrent sender 채널 = owner-close 금지 + done 방어 send).

## signaling 재협상 — wrapper 단위 직렬화와 스냅샷 계약

- **재협상은 wrapper 단위로 직렬화하고, 두 임계구역을 같은 뮤텍스로 묶는다.** `SignalingState() == stable` 확인 + `CreateOffer` + `SetLocalDescription`이 한 임계구역(`Negotiate`), `SetRemoteDescription` + pending 플래그 소거가 다른 임계구역(`ApplyAnswer`)이며 **둘은 반드시 같은 락**(`negotiationMu`)이어야 한다. 한쪽이라도 락 밖에 있으면 lost-wakeup 창이 열린다 — `ApplyAnswer`가 pending을 소비한 직후 `Negotiate`가 non-stable을 관측해 pending을 다시 세우면 이를 깨울 answer가 영영 오지 않아 **그 참가자의 갱신이 영구 정지**한다(에러도 panic도 없이 조용히 멈추므로 사후 진단이 어렵다). 새 offer 발행 경로를 만들 때 `PeerConnection`을 직접 만지지 말고 `Negotiate`/`ApplyAnswer`를 경유한다.
- **언버퍼드 채널 send는 락 밖에서 한다.** `EnqueueOffer` 등 `Enqueue*` 호출은 `Negotiate`가 반환한 **뒤**에 한다. 락을 쥔 채 언버퍼드 채널에 send하면 팬아웃 goroutine이 클라이언트 읽기 속도에 묶여 그 wrapper의 재협상 전체가 정체된다(위 다중 sender 채널 규칙과 짝: send 자체는 항상 `Enqueue*` 경유).
- **팬아웃 페이로드는 델타가 아니라 전송 시점 스냅샷으로 싣는다.** 전달이 실패·지연·유실될 수 있는 경로(재협상 glare, 닫힌 wrapper, 로그만 남는 실패)에서 "이번에 바뀐 것"만 실으면 **한 번의 실패 = 영구 유실**이라 수신자 상태가 되돌릴 방법 없이 어긋난다. 전송 직전에 권위 소스(예: `signalingManager.GetTracks`)에서 전체 상태를 다시 떠 replace 계약으로 보내면 실패한 전송을 다음 성공 전송이 자동 복구한다. 이때 **빈 상태도 반드시 전송**한다 — 빈 목록과 필드 부재가 구분되면 "마지막 항목 제거"를 표현할 수 없으므로 mapper는 항상 non-nil로 매핑한다.

## signaling 채널 상태 — 생성 부작용이 있는 shard 컨테이너

- **조회 경로는 컨테이너를 만들지 않는 접근자를 쓴다.** `SignalingManager.getOrCreateShard`는 읽기·teardown 경로(`Gets`/`GetTracks`/`RemoveTrack`)에서도 호출되며 없으면 `ChannelShard`를 **새로 만든다.** 외부 입력(`channel_id`)으로 조회하는 새 rpc·메서드가 이 함수를 타면 임의 ID 조회마다 shard가 쌓여 `shards` map이 무한 성장한다(메모리 누수 + DoS 표면) → `s.mu.RLock()`으로 map을 직접 조회하고 부재 시 "값 없음"을 반환하는 읽기 전용 접근자를 따로 만든다(예: `GetCallStartedAt`).
- **세션 경계 값은 컨테이너 생성 시점이 아니라 0→1 전이 시점에 기록한다.** 컨테이너가 읽기 부작용으로도 생기므로 "shard가 생겼다 = 통화가 시작됐다"가 성립하지 않는다. `callStartedAt` 같은 세션 시작 값은 `Save`의 `len(shard.wrappers) == 0` 분기(= 첫 참가자 입장)에서만 기록하고, 길이 판정과 대입을 `shard.mu.Lock()` **한 임계구역 안**에 둔다(락 순서는 `s.mu` → `shard.mu`로 통일 — 역순 획득 금지).
- **"컨테이너 존재"를 "상태 있음"으로 읽지 않는다 — 참가자 수로 판정한다.** 마지막 참가자가 나가면 `Delete`가 shard를 map에서 지우지만, 직후 pion teardown 콜백이 `RemoveTrack`/`Gets`를 호출해 **빈 shard를 되살린다**(부활한 빈 shard를 회수하는 주체는 현재 없다). 따라서 조회는 `len(shard.wrappers) == 0`을 반드시 검사해야 한다 — 빠뜨리면 zero time을 유효 값으로 반환해 "약 2000년 통화 중" 같은 **에러도 로그도 없는 조용한 오답**이 난다. 이 가드는 편의적 이중 안전장치가 아니라 도달 가능 경로의 **필수 가드**이며, 지울 때는 부활 경로가 사라졌음을 먼저 증명해야 한다.
