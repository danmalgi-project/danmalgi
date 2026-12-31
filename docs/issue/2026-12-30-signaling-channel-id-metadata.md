# channel_id 메타데이터를 검사하지 않는 signaling 문제

`Signaling` 핸들러는 `channel_id` 메타데이터를 검사하지 않고 읽는다.
잘못된 요청이 `INVALID_ARGUMENT` 대신 패닉, `Unknown`, 입장 성공으로 끝난다.

| 항목 | 내용 |
| --- | --- |
| 발견 | 2026-12-30 (docs/backend 재구성 중 코드 읽기) |
| 상태 | 미해결 |
| 위치 | `backend/signaling/internal/handler/signaling_handler.go` (`Signaling`) |

## 1. 증상과 원인

| 요청 | 코드의 동작 | 클라이언트가 받는 것 |
| --- | --- | --- |
| `channel_id` 없음 | `channelIdStrings[0]`에서 index out of range 패닉 | `Internal` (recovery 인터셉터) |
| 숫자가 아님 | `ParseInt` 에러를 그대로 반환 | `Unknown` |
| 0 이하 | 거르지 않고 입장 처리 | 정상 응답. 그 id의 shard가 생긴다 |

같은 파일의 `GetChannelCallStartedAt`은 0 이하를 `InvalidArgument`로 거절한다.

## 2. 영향

- 프로세스는 죽지 않는다. 패닉은 핸들러 안이라 recovery 인터셉터가 잡는다.
- 클라이언트의 잘못된 요청이 서버 에러로 보인다.
- 0 이하 id로도 통화방이 열린다. 채널 참여 자격을 확인하지 않는 문제는 [api-signaling.md](../backend/architect/api-signaling.md)에 따로 있다.

## 3. 재현

실행하지 않음, 코드로 추론. 유효한 토큰으로 `channel_id` 메타데이터 없이, 그리고 `abc`를 넣어 `Signaling` 스트림을 연다.

## 4. 해결 방향 (제안)

1. 값이 없거나, 숫자가 아니거나, 0 이하면 `codes.InvalidArgument`를 돌려준다.
2. 회귀 테스트를 추가한다. 세 경우 모두 `InvalidArgument`여야 하고 `PreSignaling`을 부르지 않아야 한다.

## 5. 함께 볼 문서

- [connection-lifecycle.md](../backend/signaling/connection-lifecycle.md#1-연결-수립)
