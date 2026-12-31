# signaling 스트림 종료 때 정리가 늦거나 빠지는 문제

`Signaling` 스트림이 끝나는 경로 중 일부에서 `PostSignaling`이 돌지 않거나, 돌아도 Redis presence를 지우지 못한다.
퇴장과 입장이 겹칠 때 참가자가 map에서 떨어진 shard에 남는 경합도 같은 정리 경로의 문제라 함께 기록한다.

| 항목 | 내용 |
| --- | --- |
| 발견 | 2026-12-30 (docs/backend 재구성 중 코드 확인) |
| 상태 | 미해결 |
| 위치 | `backend/signaling/internal/handler/signaling_handler.go` (`Signaling`), `internal/usecase/service/signaling_service.go` (`PreSignaling`, `PostSignaling`), `internal/manager/manager.go` (`Save`, `Delete`) |

## 1. 확인한 것

모두 코드를 읽어 확인했다. 재현 테스트는 돌리지 않았다.

### 1.1 half-close만으로는 퇴장 처리가 되지 않는다

recv goroutine은 `stream.Recv()`가 `io.EOF`를 돌려주면 `return`만 한다. `done`에 아무것도 보내지 않는다.
handler 본체는 `ctx.Done()`과 `done`만 기다린다. 그래서 클라이언트가 `CloseSend`만 하고 호출을 취소하지 않으면 `PostSignaling`이 돌지 않는다.
wrapper는 shard에 남고 presence도 남는다. 정리는 ctx가 취소될 때까지 미뤄진다.

### 1.2 `stream.Send` 실패가 handler에 닿지 않는다

send goroutine은 `stream.Send`가 실패하면 `wrapper.EnqueueErr(err)`를 부른다.
`Err` 채널은 버퍼가 없고, 이 채널을 읽는 쪽은 send goroutine 자신이다. 그래서 `EnqueueErr`는 `wrapper.Close()`가 `done`을 닫을 때까지 풀리지 않는다.
에러는 `done`으로 가지 않으므로 handler는 ctx 취소를 기다린다. 그동안 이 wrapper로 보내는 다른 `Enqueue*` 호출도 읽는 쪽이 없어 모두 막힌다.

### 1.3 EOF가 아닌 Recv 에러를 무시한다

recv goroutine은 `io.EOF`가 아닌 Recv 에러를 받으면 로그 없이 `continue`로 다시 `Recv`를 부른다. 에러가 스트림을 끝내지 않는다.

### 1.4 취소된 ctx로 `HDEL`을 부르고 결과를 버린다

`PostSignaling`은 handler가 넘긴 스트림 ctx를 그대로 쓴다. handler가 `ctx.Done()`으로 반환한 경우 이 ctx는 이미 취소돼 있다.
go-redis v9.17.3은 커넥션을 잡기 전에 ctx를 확인하고 `ctx.Err()`를 돌려준다(`internal/pool/pool.go`의 `ConnPool.waitTurn`). 그래서 `HDEL`은 Redis에 닿지 않는다.
`PostSignaling`은 `HDEL` 결과를 보지 않으므로 로그도 없다. presence field는 키 TTL(마지막 입장 뒤 2분)이 끝날 때까지 남는다.

라이브러리 소스를 읽어 확인했다. 실행해 확인하지는 않았다.

### 1.5 입장 때 presence 저장 에러를 버린다

`PreSignaling`은 `saveJoinedUser`의 반환값을 버린다. Redis 쓰기가 실패해도 입장은 진행되고 로그도 남지 않는다.

### 1.6 퇴장과 입장이 겹치면 참가자가 map에서 떨어진 shard에 들어간다

`Save`는 `getOrCreateShard`로 shard 포인터를 받은 뒤 `shard.mu`를 잡는다.
그 사이에 `Delete`가 같은 shard에서 마지막 wrapper를 빼고 `s.shards`에서 지우면, `Save`는 map에서 떨어진 shard에 wrapper를 넣는다.
이후 입장자는 `getOrCreateShard`가 만든 새 shard로 간다. 떨어진 참가자는 그들의 트랙을 받지 못한다. `GetChannelCallStartedAt`도 그 참가자를 세지 않는다.
그 참가자의 `PostSignaling`은 새 shard에서 자기 wrapper를 찾지 못하고 아무것도 지우지 않는다.

## 2. 추정·확인 필요

- 지금 이 저장소 안에서 `channel:<id>:voice`를 읽는 코드는 없다(grep으로 확인). 그래서 1.4와 1.5는 지금 사용자에게 보이는 증상이 없다. 이 키를 읽는 기능이 생기면 퇴장한 참가자가 남아 보인다.
- 정상 퇴장이 대부분 ctx 취소로 끝나는지는 클라이언트 구현에 달려 있다. 그렇다면 1.4 때문에 정상 퇴장에서도 presence가 거의 지워지지 않는다.
- 1.3에서 ctx가 살아 있는데 `Recv`가 계속 에러를 돌려주면 루프가 쉬지 않고 돈다. grpc-go가 그런 상태를 만드는지는 확인하지 않았다.
- handler가 이미 반환한 뒤 send goroutine이 `Err`에서 값을 받으면 `done <- err`에서 영원히 막힌다. `done`은 버퍼가 없고 이 send에는 `ctx.Done` 분기가 없다. 초기 `SendOffer` 실패나 `ctx.Done` 반환과 recv goroutine 에러가 겹칠 때 생길 수 있다. 재현하지 않았다.
- 1.2에서 pion `OnICECandidate` 콜백이 `EnqueueCandidate`에서 막힐 때 pion 내부 ICE 처리에 주는 영향은 확인하지 않았다.

## 3. 해결 방향 (제안)

1. recv goroutine이 `io.EOF`와 그 밖의 Recv 에러에서 handler에 종료를 알린다. half-close를 퇴장으로 볼지는 클라이언트 계약이므로 `docs/architect/`에서 정한다.
2. send goroutine은 `stream.Send` 실패를 `EnqueueErr`가 아니라 handler가 기다리는 채널로 직접 알린다.
3. `done`을 버퍼 1로 만들거나, `done`에 보내는 쪽도 `ctx.Done`과 함께 select한다.
4. `PostSignaling`은 `context.WithoutCancel(ctx)`에 짧은 timeout을 걸어 Redis를 정리하고, 실패하면 로그를 남긴다. `saveJoinedUser` 에러도 로그를 남기거나 입장 실패로 처리한다.
5. shard 삭제와 참가자 추가가 같은 판정을 보게 한다. 예를 들어 `Save`가 `shard.mu`를 잡은 뒤 그 shard가 아직 map에 있는지 다시 확인하고, 없으면 처음부터 다시 한다.
6. 회귀 테스트를 추가한다. half-close 뒤 `PostSignaling` 호출, ctx 취소 뒤 presence 삭제, Send 실패 뒤 handler 반환, `Save`와 `Delete`를 겹친 경우를 확인한다.

## 4. 함께 볼 문서

- [connection-lifecycle.md](../backend/signaling/connection-lifecycle.md): 종료 경로와 shard 수명주기
- [overview.md](../backend/signaling/overview.md): Redis presence
