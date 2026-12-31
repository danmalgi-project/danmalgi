# 없는 메시지를 수정하면 채널 메시지 조회가 실패하는 문제

chat의 `ModifyMessage`는 메시지가 있는지 확인하지 않는다.
없는 ID로 부르면 `user_id`가 빈 행이 생기고, 그 행이 든 `GetPreviousMessages` 페이지가 통째로 실패한다.

| 항목 | 내용 |
| --- | --- |
| 발견 | 2026-12-30 (docs/backend 재구성 중 코드 읽기) |
| 상태 | 미해결 |
| 위치 | `backend/chat/internal/repository/direct_message_repository.go` (`Update`), `internal/usecase/chat_usecase.go` (`ModifyMessage`, `GetPreviousMessages`), `internal/usecase/user_usecase.go` (`GetUsersByIDs`) |

## 1. 증상

채널의 과거 메시지 조회가 `NOT_FOUND`로 실패한다. 다시 시도해도 같다.

## 2. 원인

1. `Update`는 `UPDATE channel_messages ... WHERE channel_id = ? AND id = ?`를 조건 없이 실행한다. Cassandra의 UPDATE는 upsert다. 행이 없으면 `content`와 `updated_at`만 있는 행이 생긴다.
2. 이어지는 `FindByChannelIDAndMessageID`는 방금 생긴 행을 읽는다. 그래서 `ModifyMessage`는 성공하고 채널 멤버에게 `MODIFIED` 이벤트도 보낸다.
3. `GetPreviousMessages`는 이 행의 `user_id`를 빈 문자열로 읽는다.
4. `GetUsersByIDs`는 캐시에 없는 빈 문자열을 `ParseInt`하고 에러를 버린다. 결과인 0을 api `user_store.GetUsers`에 넣는다.
5. api의 `UserService.getUsers`는 없는 id가 하나라도 있으면 `NOT_FOUND`를 던진다. chat은 그 에러를 그대로 돌려준다.

## 3. 영향

- 그 행이 든 페이지의 조회가 실패한다. 클라이언트는 그 페이지의 ID를 받지 못하므로 더 과거로 넘어갈 cursor도 얻지 못한다.
- `message_id`는 요청 값을 그대로 쓴다. 아주 큰 ID를 넣으면 그 행이 최신 행이 되어 첫 페이지부터 실패한다.
- 최신 행이면 `GetLastMessages`가 `user_id` 파싱에 실패해 그 채널의 미리보기를 뺀다.
- `CountAfter`는 `user_id`가 요청자와 다르면 센다. 그래서 이 행은 안 읽은 메시지로 잡힌다.
- 다른 기기나 다른 유저가 지운 메시지를 수정하는 정상 사용에서도 생길 수 있다.
- chat은 작성자와 채널 멤버십을 확인하지 않는다. 유효한 토큰이 있으면 아무 채널에나 만들 수 있다.

## 4. 재현

실행하지 않음, 코드로 추론.

1. `SendMessage`로 메시지를 보내고 `DeleteMessage`로 지운다.
2. 같은 `message_id`로 `ModifyMessage`를 부른다.
3. 그 채널에 `GetPreviousMessages`를 부른다.

## 5. 해결 방향 (제안)

1. `ModifyMessage`는 먼저 조회하고, 없으면 `NOT_FOUND`를 돌려준다. 조회와 UPDATE 사이의 삭제까지 막으려면 `UPDATE ... IF EXISTS`를 쓴다. 이 구문은 lightweight transaction이라 비용이 늘어난다.
2. `GetPreviousMessages`는 `user_id`가 빈 행을 건너뛴다. 이미 생긴 행 때문에 필요하다.
3. 운영 데이터에 `user_id`가 빈 행이 있는지 확인하고 지운다.
4. 회귀 테스트를 추가한다. 없는 ID 수정은 에러를 내고 행을 만들지 않아야 한다.

## 6. 함께 볼 문서

- [message-lifecycle.md](../backend/chat/message-lifecycle.md#4-작성자-검증이-없다)
