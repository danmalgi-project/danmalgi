# backend/signaling

WebRTC 시그널링 서버 문서. 코드는 [`backend/signaling/`](../../../backend/signaling/)에 있다.

| 문서 | 내용 |
| --- | --- |
| [webrtc-signaling-flow.md](webrtc-signaling-flow.md) | 시그널링 전체 흐름 (SFU 토폴로지, offer 주체, 재협상) |
| [api-signaling.md](../architect/api-signaling.md) | api 와의 계약 — JWT 공유, `GetUsers` 응답 형태 |
| [이슈 기록](../../issue/2026-07-19-signaling-unknown-user-panic.md) | 존재하지 않는 userId 로 인한 패닉 (미해결) |

서버 간 계약은 [`docs/backend/architect/`](../architect/), 클라이언트와의 계약은 [`docs/architect/`](../../architect/)에 둔다.
