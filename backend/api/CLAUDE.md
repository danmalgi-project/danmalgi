# backend/api

Spring Boot 4 + Spring gRPC 기반 백엔드 서버. Java 21 / PostgreSQL / Redis / Cloudflare R2.
`backend/chat`, `backend/signaling` 과 함께 도는 3개 서버 중 하나다.
저장소 공통 규칙(브랜치, 커밋, 테스트, 시크릿)은 루트 `AGENTS.md` 를 따른다.

이 파일은 **짧게 유지한다.** 자세한 내용은 저장소 루트의 `docs/backend/api/` 에 있고, 여기에는 포인터와
반드시 지켜야 할 규칙만 둔다.

---

## 작업 시작 전에 읽을 것

| 상황 | 문서 |
|---|---|
| 처음 이 리포를 만짐 | [docs/backend/api/README.md](../../docs/backend/api/README.md) — 읽는 순서가 적혀 있다 |
| 코드를 쓰기 전 | [docs/backend/api/04-conventions/code-conventions.md](../../docs/backend/api/04-conventions/code-conventions.md) |
| RPC 를 추가·수정 | [docs/backend/api/04-conventions/grpc-contract.md](../../docs/backend/api/04-conventions/grpc-contract.md) |
| 예외를 던질 때 | [docs/backend/api/04-conventions/error-catalog.md](../../docs/backend/api/04-conventions/error-catalog.md) |

용어(`Relation` vs `Friendship`, `DMC` vs `UDMC`)를 모르면
[domain-glossary.md](../../docs/backend/api/01-foundation/domain-glossary.md) 부터 본다.

---

## 명령

이 디렉터리(`backend/api`)에서 실행한다.

| 명령 | 용도 |
|---|---|
| `./gradlew test` | **기본 검증** — proto 생성 → 컴파일 → 단위 테스트 |
| `./gradlew clean build -x test` | clean build |
| `./gradlew test --tests '<패턴>'` | 일부 테스트만 |
| `./gradlew bootRun` | 로컬 기동 (`application.yaml` 필요) |
| `docker build -f backend/api/Dockerfile .` | Docker 이미지 (**저장소 루트**에서 실행) |

proto 는 Gradle 이 빌드 때 루트의 `proto/danmalgi`, `backend/proto/danmalgi` 에서 직접 생성한다.

---

## 손대면 안 되는 것

- proto — 정본은 저장소 루트의 `proto/danmalgi`(공개)와 `backend/proto/danmalgi`(내부)다.
  다른 서버·클라이언트와의 계약이므로, 스키마 변경이 필요하면 구현을 멈추고 사용자에게 알린다.
- `build/generated/**` — proto 생성 코드.
- `src/main/resources/application.yaml` — `.gitignore` 대상이고 **평문 시크릿**이 들어 있다.
  커밋하지 않는다. 설정 예시는 `application-example.yaml` 에 키 이름만 추가한다.
- 문서·커밋·코드 어디에도 시크릿 값을 쓰지 않는다. 키 이름까지만.

---

## 코드 규칙 (요약 — 근거는 code-conventions.md)

- 패키지는 **도메인 우선, 그 안을 레이어로**. (`user/grpc`, `user/service`, …)
- 요청 흐름: gRPC 핸들러 → validator → service → mapper. 구현도 이 순서로 한다.
- proto 타입과 `StreamObserver` 는 `grpc/` 패키지를 넘지 않는다.
- 엔티티에 `@Setter` 를 쓰지 않는다. 정적 팩토리 + 의도가 드러나는 `updateXxx()`.
- validator 는 `IllegalArgumentException` 만, 형식 검사만. 존재·권한은 service 의 도메인 예외.
- 도메인 예외는 `GrpcException` 을 구현해 status 를 스스로 선언한다.
- 주석은 **한글**로, 무엇이 아니라 **왜**를 적는다. 미완성 상태는 명시한다.

### 테스트는 구현과 같이 쓴다

메서드 하나당 테스트 클래스 하나, 소스와 **같은 패키지**, 이름은
`<Class><MethodPascal>Test` (mapper/validator 는 접두어 없는 `<MethodPascal>Test` 도 쓴다).
테스트 메서드명은 한글로 `{메서드}_{상황}_{기대}`. 단언은 AssertJ.
테스트가 깨지면 **원인을 고친다.** 단언을 약화시키거나 검사를 끄지 않는다.

---

## 문서 유지

동작을 바꾸는 변경은 `docs/backend/api/` 의 해당 절을 **같이 고친다.**
새 문서는 `docs/backend/api/README.md` 의 디렉터리 기준표에 따라 넣고 목록에 한 줄 추가한다.
코드를 읽으면 알 수 있는 것은 문서에 쓰지 않는다. **왜 그런지**와 **빈틈**을 쓴다.
