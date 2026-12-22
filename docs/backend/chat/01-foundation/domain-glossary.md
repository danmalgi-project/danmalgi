# 용어 사전

이 리포에서 쓰는 말들. **같은 단어가 코드 위치에 따라 다른 것을 가리키는 경우**가 있어서,
헷갈리는 짝은 마지막 절에 따로 모았다.

---

## 채팅방

**채널 (channel)**
대화가 오가는 단위. 이 서버는 `channel_id(int64)` 만 알고 **누가 속했는지는 모른다.**
Cassandra 파티션 키이자 Redis 키의 단위이며, 채널을 만드는 것도 지우는 것도 backend 몫이다.

**메시지 (message)**
채널에 쌓이는 한 건. 본문(`content`)과 첨부(`file`) 중 하나만 있어도 되고 둘 다 있어도 된다.
ID 는 snowflake 로 발급하며 그 값이 곧 시간 순서다 ([message-lifecycle.md](../02-domain/message-lifecycle.md#2-id-가-곧-순서다)).

**메시지 상태 (`MessageStatus`)**
`NONE` / `MODIFIED` / `DELETED`. **저장된 상태가 아니라 스트림으로 흘려보내는 이벤트의 종류**다.
DB 의 `status` 컬럼은 항상 `0` 이고, 수정·삭제는 행 자체를 바꾼다.

---

## 사람과 기기

**유저 (user)**
backend 가 원본을 가진 계정. 이 서버는 사본만 들고 다닌다. 프로필을 바꾸는 경로도 없다.

**디바이스 (device)**
접속 단위. 같은 유저가 여러 기기로 붙을 수 있어서 **접속 상태는 디바이스 단위로 기록한다.**
다만 푸시 판정은 유저 단위다 — 기기 하나라도 온라인이면 그 유저는 접속 중으로 본다.
식별자는 JWT 의 `deviceId` claim 에서 온다.

**온라인 (online)**
"그 기기가 전달 큐에 들어가 있다" 는 뜻이다. 로그인 여부도, 앱 실행 여부도, 특정 채널을 보고
있는지도 아니다 — 스트림이 채널과 무관하게 기기당 하나라서, 큐에 있으면 유저가 속한 모든 채널에서
온라인이다 ([presence-and-streaming.md](../02-domain/presence-and-streaming.md#2-온라인-은-전달-큐에-있느냐다)).
FCM 판정에서는 다른 인스턴스의 전달 큐에 있는 것(Redis presence)도 온라인으로 친다.

---

## 첨부

**key**
R2 에 저장된 객체의 이름(`uuid.확장자`). **DB 에 저장되는 것은 이 값이다.**

**presigned URL**
key 로 그때그때 발급하는 임시 접근 URL. 유효 기간이 있어 **저장하지 않는다.**
클라이언트에게 내려가는 값은 항상 이쪽이다 ([file-storage.md](../03-integration/file-storage.md#2-key-만-저장하고-볼-때마다-발급한다)).

---

## 서버 경계

**public proto / private proto**
저장소 루트의 `proto/danmalgi` 는 앱과 공유하는 외부 API, `backend/proto/danmalgi` 는 서버 간 내부 API.
둘 다 다른 서버·클라이언트와의 계약이다 ([proto-workflow.md](../04-conventions/proto-workflow.md)).

**사용자 JWT / 서비스 JWT**
앱이 보내는 토큰과 backend 가 서버 간 호출에 싣는 토큰. 검증 경로도 다르고 결과도 다르다 —
사용자 토큰만 컨텍스트에 유저를 채운다 ([backend-contract.md](../03-integration/backend-contract.md#3-인증-경계)).

**`*_store` 서비스**
서버 간 배치 조회 API 의 이름 규칙. **이름만 보고 방향을 판단하면 안 된다** — `chat_store` 는
이 서버가 구현하고, 나머지(`user_store`, `device_store`, `dm_store`)는 이 서버가 호출한다.

---

## 자주 틀리는 짝

| 짝 | 차이 |
|---|---|
| `DirectMessage` vs `Message` | 앞은 **저장 표현**(Cassandra 행, `Filepath` 에 key), 뒤는 **전달 표현**(스트림/푸시, `Filepath` 에 URL). 이름에 "Direct" 가 붙었지만 1:1 대화 전용이라는 뜻은 아니다 |
| key vs URL | 저장은 key, 응답은 URL. 조회 경로에서는 같은 필드가 도중에 URL 로 덮어써진다 |
| `status` 컬럼 vs `MessageStatus` | 컬럼은 항상 `0`, enum 은 스트림 이벤트 종류 |
| 온라인 vs 로그인 | 온라인은 "기기가 전달 큐에 있음". 앱이 꺼져 있거나 스트림이 끊기면(keepalive 로 감지되기 전까지는 최대 약 90초 늦게) 오프라인이다 |
| 디바이스 단위 vs 유저 단위 | 전달 큐는 **기기 단위**, 푸시 필터는 **유저 단위**다. 기기 하나라도 스트림으로 받으면 그 유저의 다른 기기에는 푸시하지 않는다(도메인 규칙, [push-delivery.md](../03-integration/push-delivery.md#필터는-유저-단위다)) |
| `chat_store` vs `user_store` | 전자는 우리가 **서버**, 후자는 우리가 **클라이언트** |
| `channel_id` vs `deviceId` | 채널은 `int64`, 디바이스는 문자열. Cassandra 의 `user_id` 도 문자열이라 유저 ID 는 경로에 따라 타입이 바뀐다 |

---

## 함께 볼 문서

- [system-overview.md](system-overview.md) — 이 용어들이 어느 경계에 속하는지
- [data-model.md](data-model.md) — 각 용어가 실제 저장소에서 어떤 모양인지
