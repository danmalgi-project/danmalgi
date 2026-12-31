# backend/signaling

Go WebRTC 시그널링 서버 (gRPC 양방향 스트림, pion/webrtc).
저장소 공통 규칙(브랜치, 커밋, 테스트, 시크릿, Windows/CRLF)은 루트 `AGENTS.md`를 따른다. 설계와 동작은 [docs/backend/signaling](../../docs/backend/signaling/README.md)이 정본이다.

## 명령

이 디렉터리(`backend/signaling`)에서 실행한다.

| 명령 | 용도 |
| --- | --- |
| `go build ./...` | 빌드 |
| `go test ./...` | 테스트 (`-race`는 Windows에서 PowerShell로) |
| `go vet ./...` | 정적 검사 |
| `../scripts/gen-proto.sh signaling` | proto → `pkg/gen` 재생성 (`--check`로 어긋남만 확인) |

`pkg/gen`은 생성물이다. 직접 고치지 않는다. 절차는 [proto-workflow.md](../../docs/backend/architect/proto-workflow.md).

⚠ `.github/go.yaml`은 저장소 루트의 `.github/workflows/`에 있지 않아 GitHub Actions가 읽지 않는다. 위 명령을 직접 돌린다.

## 서버 코드 규칙

이유와 동작은 링크한 문서에 있다.

wrapper 채널 ([connection-lifecycle.md](../../docs/backend/signaling/connection-lifecycle.md))
- `PeerConnectionWrapper`의 `Offer`, `Candidate`, `Err` 채널을 close하지 않는다. 종료는 `wrapper.Close()`로만 알린다.
- wrapper 채널에 직접 `ch <-` 하지 않는다. `EnqueueOffer`, `EnqueueCandidate`, `EnqueueErr`만 쓴다. 새 채널과 새 send 지점도 같다.

재협상과 팬아웃 ([track-fanout.md](../../docs/backend/signaling/track-fanout.md))
- offer를 만드는 새 경로는 `PeerConnection`을 직접 만지지 않는다. `Negotiate`와 `ApplyAnswer`를 거친다.
- `Negotiate`와 `ApplyAnswer`는 같은 `negotiationMu`를 쓴다. 한쪽을 락 밖으로 빼지 않는다.
- `Enqueue*`는 `Negotiate`가 반환한 뒤 락 밖에서 부른다.
- offer 명단은 `SendOffer`가 전송 직전 `GetTracks`에서 다시 뜬 전체 스냅샷으로 싣는다. 호출자가 델타를 넘기지 않는다. 빈 목록도 보낸다.
- `removeTrack`은 매니저에서 먼저 지운 뒤 offer를 보낸다. 매니저 제거를 `defer`로 미루거나 뒤로 옮기지 않는다.
- echo 필터는 wrapper 순회 안에서 트랙 단위로 건다. 자기 wrapper를 통째로 건너뛰지 않는다.

채널 shard ([connection-lifecycle.md](../../docs/backend/signaling/connection-lifecycle.md))
- 외부 입력 `channel_id`로 조회하는 새 경로는 `getOrCreateShard`를 쓰지 않는다. 읽기 전용 접근자를 만든다(예: `GetCallStartedAt`).
- `callStartedAt` 같은 세션 시작 값은 `Save`의 0→1 전이에서, 같은 `shard.mu` 임계구역 안에서 기록한다.
- shard가 있는지로 "통화 중"을 판정하지 않는다. `len(shard.wrappers)`로 판정한다. `GetCallStartedAt`의 0명 가드를 지우지 않는다.
- `s.mu`를 쥔 채 `shard.mu`를 잡지 않는다. `Delete`가 반대 순서로 잡는다.

식별 축 ([overview.md](../../docs/backend/signaling/overview.md))
- 새 클라이언트나 어댑터 경로를 만들면 userId(실존, 참가자별 유니크)와 deviceId(연결별 유니크)를 함께 점검한다.

## 보조 도구(`tools/`)

- 자체 proto 사본을 두지 않는다. 서버의 `pkg/gen`만 참조한다. 사본은 서버 계약과 어긋나 연결이 되지 않는다.
- 별도 Go 모듈은 `go.work`의 `use`에 `backend/signaling`을 넣어 `pkg/gen`을 참조한다. 서버 모듈을 `require`하지 않고 `go mod tidy`를 돌리지 않는다. 지금 툴체인에서는 워크스페이스 멤버를 원격 조회해 빌드가 깨진다. `go build`, `go vet`, `go test`로만 검증한다.
- `pkg/util/token`의 `Generate`와 `Validate`는 호출 시점에 env `JWT_SECRET`을 읽는다. 플래그(`--jwt-secret`)로 받은 값은 `main()` 초입에서 `os.Setenv("JWT_SECRET", ...)`로 넣는다. 빠뜨리면 빈 시크릿으로 서명돼 서버 검증만 조용히 실패한다.
- `run.sh`와 `run.ps1`은 정해진 키만 어댑터 프로세스에 넣는다(`run.sh`의 `for key in GRPC_ADDR ...` 루프). 어댑터가 새 env에 의존하면 이 루프나 별도 `export`도 고친다. 값은 서버 `.env`에서 읽어 넣는다.
