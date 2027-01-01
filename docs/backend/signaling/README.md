# backend/signaling

WebRTC 시그널링 서버(SFU) 문서. 코드는 [`backend/signaling/`](../../../backend/signaling/)에 있고, 실행 방법과 환경 변수는 [`backend/signaling/README.md`](../../../backend/signaling/README.md)에 있다.

## 문서

| 문서 | 내용 |
| --- | --- |
| [overview.md](overview.md) | SFU 토폴로지, offer 주체, 컴포넌트, RPC 두 개(`Signaling`, `GetChannelCallStartedAt`), 서버 상태(shard, Redis presence, `callStartedAt`), 식별 축 |
| [connection-lifecycle.md](connection-lifecycle.md) | 인증과 입장, 핸들러 goroutine, 종료 경로, wrapper 채널 규칙, shard 생성·삭제 규칙 |
| [track-fanout.md](track-fanout.md) | 트랙 팬아웃, echo 방지, 명단 스냅샷 계약, 재협상과 glare, 클라이언트가 지킬 것 |

## 읽는 순서

1. [overview.md](overview.md)에서 구조와 서버가 들고 있는 상태를 본다.
2. 그다음은 만질 기능의 문서를 고른다. 입장, 종료, shard를 만지면 [connection-lifecycle.md](connection-lifecycle.md), 트랙과 재협상을 만지면 [track-fanout.md](track-fanout.md)다.

## 빈틈

설명은 링크한 곳에 한 번만 있다.

| 빈틈 | 문서 |
| --- | --- |
| `track_type`이 proto enum과 한 칸 어긋나 오디오가 `CAM_AUDIO`로 나간다 | [track-fanout.md](track-fanout.md#2-offer에-실리는-트랙-정보) |
| 신규 입장자에게 기존 트랙의 m-line이 붙지 않는다. 입장 트리거 팬아웃은 미구현 | [track-fanout.md](track-fanout.md#기존-트랙은-누군가-트랙을-켤-때만-붙는다) |
| Redis presence TTL이 신규 입장 때만 갱신된다 | [overview.md](overview.md#redis-presence) |
| half-close, Send 실패 때 정리가 돌지 않고, 취소된 ctx로 `HDEL`이 실패한다 | [connection-lifecycle.md](connection-lifecycle.md#스트림이-끝나는-경로), [이슈 #19](https://github.com/danmalgi-project/danmalgi/issues/19) |
| 퇴장과 입장이 겹치면 참가자가 map에서 떨어진 shard에 들어갈 수 있다 | [connection-lifecycle.md](connection-lifecycle.md#5-채널-상태shard의-생성과-삭제), [이슈 #19](https://github.com/danmalgi-project/danmalgi/issues/19) |
| 되살아난 빈 shard를 회수하지 않는다 | [connection-lifecycle.md](connection-lifecycle.md#마지막-참가자가-나간-뒤-빈-shard가-되살아난다) |
| `channel_id` 메타데이터가 없으면 패닉한다(recovery가 잡는다) | [connection-lifecycle.md](connection-lifecycle.md#1-연결-수립), [이슈 #18](https://github.com/danmalgi-project/danmalgi/issues/18) |
| 인증 분기에 쓰이지 않는 `chat_store` 경로가 남아 있다 | [connection-lifecycle.md](connection-lifecycle.md#1-연결-수립) |
| `webrtc-adapter` 재연결 시 리소스 누적, run 스크립트 end-to-end 미확인 | [track-fanout.md](track-fanout.md#6-클라이언트가-지킬-것) |
| `deviceId`가 겹치는 두 연결은 한쪽 퇴장이 상대 presence까지 지운다 | [overview.md](overview.md#6-식별-축-3개) |
| 채널 참여 자격을 api에 확인하지 않는다. `GetChannelCallStartedAt`도 같다 | [api-signaling.md](../architect/api-signaling.md) |

## 함께 볼 문서

- [api-signaling.md](../architect/api-signaling.md): api와의 계약 (JWT 공유, `GetUsers` 응답 형태, 채널 id)
- [architect/overview.md](../architect/overview.md): 백엔드 서버 구성
- [이슈 #19: 스트림 종료 정리](https://github.com/danmalgi-project/danmalgi/issues/19)
- 클라이언트와의 계약은 [`docs/architect/`](../../architect/README.md)에 둔다.
