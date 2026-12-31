# backend/chat 문서

채팅 서버의 설계, 동작, 이유, 빈틈을 적는다. 코드는 [`backend/chat/`](../../../backend/chat/)에 있고, 문서 안의 코드 경로(`internal/...`, `pkg/...`)는 그 디렉터리 기준이다.

API 시그니처, 메서드 목록, 컬럼 정의는 적지 않는다. proto(`proto/danmalgi`, `backend/proto/danmalgi`), `erd.cql`, 코드를 본다.

---

## 1. 문서 목록

| 문서 | 답하는 질문 |
| --- | --- |
| [overview.md](overview.md) | chat은 무엇을 소유하나. 용어는 무슨 뜻이고 데이터는 어디에 있나 |
| [message-lifecycle.md](message-lifecycle.md) | 메시지를 보내고 고치고 지울 때 무슨 일이 일어나나 |
| [presence-and-streaming.md](presence-and-streaming.md) | 접속 여부를 어떻게 알고 메시지를 어떻게 밀어주나 |
| [push-delivery.md](push-delivery.md) | 누구에게 푸시가 가고 누구에게 안 가나 |
| [file-storage.md](file-storage.md) | 첨부가 어떻게 올라가고 내려가나 |

---

## 2. 읽는 순서

1. [overview.md](overview.md)에서 chat이 무엇을 소유하는지와 데이터 위치를 본다.
2. 그다음은 만질 기능의 문서를 고른다. 무엇을 골라야 할지 모르면 아래 빠른 참조를 본다.

---

## 3. 빠른 참조

| 알고 싶은 것 | 어디 |
| --- | --- |
| Redis 키 | [overview.md](overview.md#redis-키) |
| 읽은 위치의 저장 방식 | [overview.md](overview.md#읽은-위치--channel_read_cursors) |
| 메시지 정렬이 왜 snowflake에 묶여 있나 | [message-lifecycle.md](message-lifecycle.md#2-id가-곧-순서다) |
| 저장 뒤에 실패하면 | [message-lifecycle.md](message-lifecycle.md#5-실패는-되돌리지-않는다) |
| 온라인 판정을 왜 전달 큐로 하나 | [presence-and-streaming.md](presence-and-streaming.md#2-온라인은-전달-큐에-있느냐다) |
| 서버를 여러 대로 못 늘리는 이유 | [presence-and-streaming.md](presence-and-streaming.md#7-단일-인스턴스-전제) |
| 푸시가 안 가는 경우 | [push-delivery.md](push-delivery.md#3-누구에게-가지-않나) |
| 첨부 URL을 왜 저장하지 않나 | [file-storage.md](file-storage.md#2-key만-저장하고-볼-때마다-발급한다) |

---

## 4. 알려진 빈틈

설명은 링크한 본문의 ⚠에 있다.

| 항목 | 어디 |
| --- | --- |
| 채널 멤버십을 확인하지 않는다 | [overview.md](overview.md#1-무엇을-소유하고-무엇을-맡기나) |
| `GetUsers`가 빈 응답을 주면 패닉으로 죽는다 | [overview.md](overview.md#2-요청이-지나가는-길) |
| 스키마 마이그레이션이 없다 | [overview.md](overview.md#5-데이터) |
| `status` 컬럼은 죽은 필드다 | [overview.md](overview.md#channel_messages--메시지) |
| 조회 `limit`에 상한이 없다 | [message-lifecycle.md](message-lifecycle.md#2-id가-곧-순서다) |
| 남의 메시지를 수정하고 삭제할 수 있다 | [message-lifecycle.md](message-lifecycle.md#4-작성자-검증이-없다) |
| 없는 메시지를 수정하면 행이 생기고 채널 조회가 실패한다 | [message-lifecycle.md](message-lifecycle.md#4-작성자-검증이-없다), [이슈](../../issue/2026-12-30-chat-modify-missing-message.md) |
| 저장 뒤 실패를 재시도하면 중복 저장된다 | [message-lifecycle.md](message-lifecycle.md#5-실패는-되돌리지-않는다) |
| 수정·삭제 이벤트는 유실될 수 있다 | [message-lifecycle.md](message-lifecycle.md#6-수정삭제는-이벤트로-전달한다) |
| 끊긴 연결을 늦게 감지한다 | [presence-and-streaming.md](presence-and-streaming.md#5-끊김-감지는-keepalive에-맡긴다) |
| 비정상 종료 뒤 presence가 남는다 | [presence-and-streaming.md](presence-and-streaming.md#6-서버-종료) |
| 인스턴스를 하나만 띄울 수 있다 | [presence-and-streaming.md](presence-and-streaming.md#7-단일-인스턴스-전제) |
| 방치된 기기가 다른 기기의 푸시를 막는다 | [push-delivery.md](push-delivery.md#필터는-유저-단위다) |
| 푸시 실패와 죽은 토큰을 처리하지 않는다 | [push-delivery.md](push-delivery.md#5-발송은-best-effort다) |
| 대상 토큰이 500개를 넘으면 푸시가 모두 실패한다 | [push-delivery.md](push-delivery.md#5-발송은-best-effort다), [이슈](../../issue/2026-12-30-chat-fcm-token-limit.md) |
| BMP 등은 전송이 거부되고 GIF는 첫 프레임만 남는다 | [file-storage.md](file-storage.md#3-이미지를-webp로-바꾸는-이유) |
| 업로드 한도가 파일 정책보다 작고 타입 검증이 없다 | [file-storage.md](file-storage.md#4-업로드-경로의-한계) |
| 첨부 객체를 지우지 않는다 | [file-storage.md](file-storage.md#5-객체는-지워지지-않는다) |
| CI와 린터가 없다 | [overview.md](overview.md#6-검사와-mock) |
| mock 4개가 `.mockery.yaml`에 없다 | [overview.md](overview.md#6-검사와-mock) |

서버 사이에 걸친 빈틈(서비스 JWT, 토큰 전파, 멤버십 캐시, 기기 없는 참여자, 채널 미리보기, 채널 이름, 도메인 에러 코드)의 정본은 [api-chat.md](../architect/api-chat.md)다.

---

## 5. 고치는 기준

- **동작을 바꾸는 PR은 문서도 같이 고친다.**
- **코드를 열면 보이는 것은 쓰지 않는다.** 왜 그런지, 바꾸면 무엇이 깨지는지를 쓴다.
- **빈틈 설명은 본문의 ⚠ 한 곳에만 둔다.** 위 색인에는 한 줄과 링크만 넣고, 고치면 함께 지운다.
- 명령과 코드 규약은 문서가 아니라 [`backend/chat/AGENTS.md`](../../../backend/chat/AGENTS.md)에 둔다.

---

## 함께 볼 문서

| 무엇 | 어디 |
| --- | --- |
| api와의 계약 | [api-chat.md](../architect/api-chat.md) |
| 클라이언트의 스트림·이벤트·FCM 처리 | [chat-message-delivery.md](../../architect/chat-message-delivery.md) |
| proto와 생성물 | [proto-workflow.md](../architect/proto-workflow.md) |
| 접속 판정 레이스의 원인과 해결 | [이슈 기록](../../issue/2026-10-14-receive-message-presence-race.md) |
| 명령과 코드 규약 | [`backend/chat/AGENTS.md`](../../../backend/chat/AGENTS.md) |
| 실행 방법과 환경 변수 | [`backend/chat/README.md`](../../../backend/chat/README.md) |
| api 서버 문서 | [`docs/backend/api/`](../api/README.md) |
