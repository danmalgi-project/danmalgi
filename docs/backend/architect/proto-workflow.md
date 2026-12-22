# proto 작업 규약

proto 정본은 모노레포 루트에 있고, Go 서버(chat, signaling)에는 생성물(`pkg/gen`)만 들어온다. 그 생성물은 커밋된다.
api(Java)는 Gradle 빌드 때 생성하고 커밋하지 않는다.
경로는 모두 저장소 루트 기준이다.

---

## 1. 큰 그림

```mermaid
flowchart LR
    P1["공개 API<br/>(proto/danmalgi)"]
    P2["내부 API<br/>(backend/proto/danmalgi)"]
    G["protoc<br/>backend/scripts/gen-proto.sh"]
    O["backend/{chat,signaling}/pkg/gen/**<br/>커밋된다"]
    C["코드"]

    P1 --> G
    P2 --> G
    G --> O
    O --> C
```

| 경로 | 무엇 | 고칠 수 있나 |
|---|---|---|
| `proto/danmalgi` | 앱과 공유하는 외부 API | 예 — 앱·다른 서버와의 계약이므로 `docs/architect/` 합의 후 |
| `backend/proto/danmalgi` | 서버 간 내부 API (api, chat, signaling) | 예 — 영향받는 서버와 합의 후 |
| `backend/{chat,signaling}/pkg/gen` | protoc 산출물 | 아니오 — 재생성으로만 |

---

## 2. 왜 생성물을 커밋하나

빌드에 protoc 과 플러그인이 필요 없게 하려는 것이다. 새로 받은 사람이 `go build` 만으로 돌릴 수 있고,
CI 도 Docker 빌드도 도구 설치 없이 끝난다.

대가는 **생성물이 낡을 수 있다**는 것이다. proto 를 갱신하고 재생성을 잊으면 코드와 계약이 어긋난 채로
커밋된다. `backend/scripts/gen-proto.sh --check` 가 이걸 잡는다 — 임시 디렉터리에 다시 생성해서
`pkg/gen` 과 비교한다.

> ⚠ protoc 이나 플러그인 **버전이 팀과 다르면 헤더 주석만으로도 차이가 난다.**
> 즉 진짜 누락과 버전 차이가 같은 신호로 보인다. 차이가 뜨면 내용이 실제로 다른지 직접 봐야 한다.

---

## 3. 왜 이렇게 생성하나

### go import path 를 M 플래그로 준다

proto 는 **여러 Go 서버가 공유**한다. 파일에 `go_package` 를 고정하면 다른 서버에서
쓸 때 경로가 맞지 않는다. 그래서 스크립트가 **생성 시점에** 서버마다 자기 `go.mod` 모듈 경로로 지정한다.
공개·내부 proto 모두 같은 방식이다.

### public 과 private 을 나눠서 생성한다

include path 가 다르기 때문이다. 한 번에 돌리면 같은 파일이 두 canonical name 으로 등록되어 충돌한다.

| 대상 | include | 결과 경로 |
|---|---|---|
| public | `-I proto/danmalgi` | `pkg/gen/public/<도메인>/v1` |
| private | `-I backend/proto/danmalgi -I proto/danmalgi` | `pkg/gen/private/<도메인>/v1` |

private 이 public 의 메시지를 import 하기 때문에 두 번째에도 public 을 include 로 넣는다.
같은 M 플래그를 주어야 import 한 타입이 **같은 Go 타입**을 가리킨다.

### 쓰지 않는 파일은 제외한다

`etc/room.proto` 는 예전 proto-build 용이라 `go_package` 가 다른 모듈을 가리킨다.
`proto/danmalgi` 에는 남아 있지만 생성 대상에서 명시적으로 뺀다.

---

## 4. 바꿔야 할 때

1. **계약부터 합의한다.** 공개 proto 는 `docs/architect/`, 내부 proto 는 `docs/backend/architect/` 기준이다.
2. `proto/danmalgi` 또는 `backend/proto/danmalgi` 를 고친다.
3. 재생성한다 — `backend/scripts/gen-proto.sh` (Go 서버 전체). api(Java)는 Gradle 빌드 때 생성된다.
4. **proto·생성물·코드 변경을 같은 커밋에** 담는다. 나누면 중간 커밋이 빌드되지 않는다.
5. 새 RPC 를 구현했다면 서버를 띄우고 도달을 확인한다.

---

## 5. 구현 누락이 빌드로 잡히지 않는다

> ⚠ Go 서버의 핸들러가 생성된 `Unimplemented*Server` 를 임베드한다. proto 에 RPC 가 추가돼도 **컴파일은
> 통과하고**, 그 RPC 는 런타임에 `UNIMPLEMENTED` 를 돌려준다. 즉 구현을 빠뜨려도 빌드는 초록이다.

임베드를 뺄 수도 있지만 그러면 proto 가 바뀔 때마다 컴파일이 깨져서 단계적 반영이 불가능해진다.
지금은 그 편의를 택했으므로 **확인은 사람이 해야 한다.** 4번 절차의 마지막 단계가 그것이다.

---

## 6. 알려진 빈틈

| 항목 | 현재 상태 |
|---|---|
| 생성물 신선도 검사 | **수동** — `backend/scripts/gen-proto.sh --check`. 버전 차이와 실제 누락을 구분하지 못한다 |
| RPC 구현 누락 | **런타임에만** — `Unimplemented*Server` 임베드 |
| protoc 버전 고정 (Go) | **없음** — 각자 설치한 protoc 와 `protoc-gen-go@latest` 로 생성한다. api(Java)는 Gradle 이 spring-grpc BOM 으로 고정한다 |

---

## 7. 함께 볼 문서

- [api-chat.md](api-chat.md), [api-signaling.md](api-signaling.md), [grpc-contract.md](grpc-contract.md) — 이 proto 들이 정의하는 계약의 내용
- [chat code-conventions.md](../chat/04-conventions/code-conventions.md) — 생성 코드를 다루는 일반 원칙
- `backend/scripts/gen-proto.sh -h` — 옵션 전체
