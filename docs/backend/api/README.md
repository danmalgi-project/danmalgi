# api

API 서버 문서. 코드는 [`backend/api/`](../../../backend/api/)에 있다. 코드만 봐서는 알 수 없는 것, 즉 왜 그렇게 되어 있는지와 무엇을 조심해야 하는지를 적는다.
RPC 시그니처는 `proto/danmalgi`(external)와 `backend/proto/danmalgi`(internal)가 정본이다. 서버 사이 계약은 [`../architect/`](../architect/README.md), 클라이언트와의 계약은 [`docs/architect/`](../../architect/README.md)에 있다.

## 문서

| 문서 | 다루는 것 |
| --- | --- |
| [overview.md](overview.md) | api의 책임, 헷갈리는 이름(`Relation`/`Friendship`, DMC/UDMC, external/internal), 데이터 지도와 테이블별 함정, Redis 키, 지워지지 않는 것 |
| [auth-and-identity.md](auth-and-identity.md) | OAuth → pending 세션 → Register, 인터셉터 판정, Context 키, JWT, Apple nonce·code 교환 |
| [relationship.md](relationship.md) | `Relation`·`Friendship` 상태 전이, outgoing/incoming, 친구 찾기 |
| [dm-channel.md](dm-channel.md) | 1:1 중복 방지(advisory lock), 나가기, 채널 목록·단건 조회 |
| [media-storage.md](media-storage.md) | R2 key 규칙, public URL과 presigned URL, 입력 검증 |
| [error-catalog.md](error-catalog.md) | 예외 → status 경로와 함정, 인증 실패, 클라이언트가 기대해도 되는 status |

실행 방법과 설정 키는 [`backend/api/README.md`](../../../backend/api/README.md), 코드 규칙은 [`backend/api/AGENTS.md`](../../../backend/api/AGENTS.md)에 있다.

## 읽는 순서

1. [`../architect/overview.md`](../architect/overview.md)에서 서버 3개의 책임을 본다.
2. [overview.md](overview.md)에서 이름과 데이터 위치를 익힌다. `Relation`과 `Friendship`, DMC와 UDMC를 구분하지 못하면 나머지가 읽히지 않는다.
3. [auth-and-identity.md](auth-and-identity.md)를 읽는다. 모든 RPC가 이 위에서 돈다.
4. 그다음은 만질 기능의 문서를 읽는다. RPC를 추가하거나 예외를 던지기 전에는 [error-catalog.md](error-catalog.md)와 [`../architect/grpc-contract.md`](../architect/grpc-contract.md)를 본다.

## 알려진 빈틈

설명은 링크한 문서의 ⚠에 있다.

### api 안

| 빈틈 | 문서 |
| --- | --- |
| JWT에 만료가 없다 (리프레시 체계도 없음) | [auth-and-identity.md](auth-and-identity.md#jwt) |
| name·tag 길이 초과로 Register하면 pending 세션이 소모된다 | [auth-and-identity.md](auth-and-identity.md#register의-멱등성), [이슈](../../issue/2026-12-30-api-register-long-name.md) |
| Google 로그인은 nonce가 없어 유출된 idToken을 재사용할 수 있다 | [auth-and-identity.md](auth-and-identity.md#idtoken-검증) |
| 구 앱 Apple 토큰은 nonce 없이 통과한다 (`oauth.apple.nonce-required=false`) | [auth-and-identity.md](auth-and-identity.md#apple-nonce) |
| `local` 프로필이 운영에서 켜지면 Apple 신뢰 기점이 가짜 서버로 넘어간다 | [auth-and-identity.md](auth-and-identity.md#apple-주소를-설정으로-바꿀-수-없는-이유) |
| 탈퇴·정지 전환 코드가 없고, 조회에 status 필터도 없다 | [auth-and-identity.md](auth-and-identity.md#userstatus) |
| `devices.device_id`에 UNIQUE가 없어 죽은 FCM 토큰으로 푸시가 나간다 | [overview.md](overview.md#devices) |
| 다른 계정으로 재로그인해도 `devices.user_id`가 바뀌지 않는다 (Redis와도 어긋남) | [overview.md](overview.md#devices) |
| 로그아웃 시 FCM 토큰을 지우는 경로가 없다 | [overview.md](overview.md#devices) |
| `relations`·`friends`에 UNIQUE가 없어 중복 요청·중복 친구가 생긴다 | [relationship.md](relationship.md#중복-방지가-없다) |
| Relation 상태값을 검증하지 않는다 (요청자가 `ACCEPT`, 수신자가 `CANCEL` 가능) | [relationship.md](relationship.md#relation-상태-전이) |
| 차단(`BLOCK`)이 채널 생성·메시지·푸시에 실효되지 않는다 | [relationship.md](relationship.md#friendship-상태) |
| 친구가 아니어도, 없는 유저와도 DM 채널을 만들 수 있다 | [dm-channel.md](dm-channel.md#채널-생성) |
| 1:1 방 유일성이 DB 제약이 아니라 advisory lock에 기댄다 | [dm-channel.md](dm-channel.md#11-중복-방지) |
| 채널 이름 변경과 나가기가 경쟁한다 | [dm-channel.md](dm-channel.md#삭제-순서와-락) |
| 채널 목록 참여자 조회가 N+1이고 페이지네이션이 없다 | [dm-channel.md](dm-channel.md#채널-목록-조회) |
| 업로드한 이전 이미지와 삭제된 채널의 이미지가 R2에 계속 쌓인다 | [media-storage.md](media-storage.md#키-규칙) |
| 채널 이미지의 레거시 `http` 값은 빈 URL이 된다 | [media-storage.md](media-storage.md#레거시-절대-url) |
| gRPC 수신 한도(4MB)와 이미지 검증(5MB)이 어긋난다 | [media-storage.md](media-storage.md#입력-검증) |
| `INTERNAL` 응답에 내부 예외 메시지가 그대로 나간다 | [error-catalog.md](error-catalog.md#description에-내부-정보가-그대로-나간다) |
| `jwt.secret`이 짧아도 기동되고, 그때 모든 인증 호출이 재로그인 신호가 된다 | [auth-and-identity.md](auth-and-identity.md#jwt) |
| 삭제된 채널의 메시지가 chat에 남는다 (삭제 RPC 없음) | [overview.md](overview.md#지워지지-않는-것) |
| 명시적 인덱스가 없다 | [overview.md](overview.md#ddl-auto-update의-한계) |
| 테스트를 돌려도 커버리지 리포트가 나오지 않는다 | [AGENTS.md](../../../backend/api/AGENTS.md#명령) |

### 서버 사이

| 빈틈 | 문서 |
| --- | --- |
| internal gRPC가 무인증이고 external과 같은 8080 포트에 있다 | [`../architect/grpc-contract.md`](../architect/grpc-contract.md) |
| JWT 만료가 없는 문제가 signaling에도 그대로 적용된다 | [`../architect/api-signaling.md`](../architect/api-signaling.md) |
| `user_store.GetUsers` 응답 형태를 바꾸면 signaling이 깨진다 | [`../architect/api-signaling.md`](../architect/api-signaling.md) |
| api가 보내는 유저 JWT를 chat은 서비스 JWT로 검증한다 (포맷 미합의) | [`../architect/api-chat.md`](../architect/api-chat.md) |
| 채널 멤버가 바뀌어도 chat의 채널 디바이스 캐시를 지우지 않는다 | [`../architect/api-chat.md`](../architect/api-chat.md) |
| api → chat 호출에 데드라인이 없다 | [`../architect/api-chat.md`](../architect/api-chat.md) |
| 채널 500개 초과 시 목록 미리보기가 통째로 빈다 | [`../architect/api-chat.md`](../architect/api-chat.md) |

## 이 문서들을 고치는 기준

- 코드를 읽으면 알 수 있는 것(컬럼 목록, enum 번호, 상수, 메서드 목록, 코드 조각)은 쓰지 않는다.
- 왜 그렇게 했는지, 바꾸면 무엇이 깨지는지를 쓴다. 메서드 하나의 이유는 코드 주석에 두고 문서에는 쓰지 않는다.
- 아직 없는 것도 쓴다. 빈틈은 본문에 ⚠로 한 번만 쓰고 위 색인에 한 줄을 추가한다. 서버 사이 빈틈은 architect 문서가 정본이고 여기서는 링크만 건다.
- 같은 사실은 한 곳에만 쓰고 나머지는 링크한다.
- 동작을 바꾸는 PR은 관련 문서의 해당 절을 같이 고친다. 새 문서를 만들면 위 목록에 한 줄을 추가한다.
- 시크릿 값은 쓰지 않는다. 설정 키 이름까지만 쓴다.

## 함께 볼 문서

| 위치 | 내용 |
| --- | --- |
| [`../architect/`](../architect/README.md) | 서버 3개 개요, api ↔ chat, api ↔ signaling 계약, gRPC 계약, proto 변경 절차 |
| [`../chat/`](../chat/README.md) | 메시지 저장·전달, FCM 푸시, chat이 쓰는 Redis 키 |
| [`../signaling/`](../signaling/README.md) | 시그널링 흐름 (SFU 토폴로지, offer 주체) |
| [`backend/api/README.md`](../../../backend/api/README.md) | 실행 환경, Docker, 설정 키 |
| [`backend/api/AGENTS.md`](../../../backend/api/AGENTS.md) | 명령, 손대면 안 되는 것, 코드 규칙 |
