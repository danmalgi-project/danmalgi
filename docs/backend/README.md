# backend

백엔드 문서. 처음이면 [`architect/overview.md`](architect/overview.md)에서 서버 3개의 책임과 서로 기대는 것을 먼저 본다.

| 디렉터리 | 내용 |
| --- | --- |
| [`architect/`](architect/README.md) | 백엔드 전체 개요, 서버 간 계약과 설계 |
| [`api/`](api/README.md) | API 서버 (코드: `backend/api/`) |
| [`chat/`](chat/README.md) | 채팅 서버 (코드: `backend/chat/`) |
| [`signaling/`](signaling/README.md) | WebRTC 시그널링 서버 (코드: `backend/signaling/`) |

서버 디렉터리는 모두 같은 모양이다.

- `README.md`: 문서 목록, 읽는 순서, 알려진 빈틈 색인
- `overview.md`: 그 서버가 무엇을 소유하는지, 용어, 데이터가 어디 있는지
- 그 밖의 문서: 기능 하나씩. 상태 전이, 불변식, 이유, 빈틈

## 문서와 AGENTS.md

- 설계, 동작, 이유, 빈틈은 여기 docs에 쓴다.
- 명령, 손대면 안 되는 것, 코드 규약은 각 서버의 `backend/<서버>/AGENTS.md`에 짧게 쓴다.
- 같은 사실은 한 곳에만 쓰고 다른 곳에서는 링크한다.
- 코드를 읽으면 알 수 있는 것(컬럼 목록, enum 번호, 상수, 메서드 목록)은 쓰지 않는다.

서버 코드 디렉터리에는 `docs/`를 두지 않는다. frontend와는 [`docs/architect/`](../architect/README.md)의 계약으로 협업한다.
