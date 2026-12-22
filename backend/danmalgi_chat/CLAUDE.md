# 아키텍처

## 레이어 구조

`Handler → UseCase → Repository`

- **Handler**: 외부 요청 수신, 입출력 변환, 유효성 검사
- **UseCase**: 비즈니스 로직, Repository 인터페이스에 의존
- **Repository**: DB, 캐시 등 외부 저장소 접근

## Middleware Context

auth middleware가 값을 보장하므로 Handler에서 error를 처리하지 않는다.

```go
user, _ := middleware.GetUser(ctx)
userID, _ := middleware.GetUserID(ctx)
deviceID, _ := middleware.GetDeviceID(ctx)
```

## 인터페이스 & Mocking

- 인터페이스는 구현체와 동일한 파일에 위치한다.
- mock은 [mockery](https://github.com/vektra/mockery)로 생성하며 대상 패키지의 `mocks/` 폴더에 위치한다.

```bash
mockery --name=<InterfaceName> --dir=<패키지 경로> --output=<패키지 경로>/mocks
```

---

# 테스트

테스트 코드는 대상 패키지의 `test/` 폴더에 작성한다.

```
internal/
  usecase/
    chat_usecase.go
    mocks/
    test/
      chat_usecase_test.go
  repository/
    chat_repository.go
    mocks/
    test/
      chat_repository_test.go
```

---

# 디렉토리 구조

- **internal/**: 비즈니스 로직, 서비스, 리포지토리 등 내부 코드
- **pkg/**: 외부 공개 가능한 유틸리티 및 범용 코드

---

# 모델 사용 기준

- **복잡한 작업(설계 등)**: opus 모델로 작업한다.
- **가벼운 작업(구현 등)**: sonnet 모델로 작업한다.

---

# 하네스: 개발 파이프라인 (dev-flow)

**목표:** 기능/버그 작업을 brainstorming → plan → work → review → compound 5단계 파이프라인으로 조율하여, 각 단계 사이 사용자 체크포인트로 방향을 확인하며 진행한다. review 단계는 에이전트 팀(정확성·보안·성능 렌즈)으로 교차검증하는 하이브리드 구성.

**트리거:** 기능 구현·버그 작업 요청 시 `dev-flow` 스킬을 사용하라. 후속(재실행/수정/부분 재실행)도 동일. 단순 질문은 직접 응답 가능.

**변경 이력:**
| 날짜 | 변경 내용 | 대상 | 사유 |
|------|----------|------|------|
| 2026-07-19 | 초기 구성 (brainstorm→plan→work→review→compound, 서브 에이전트 파이프라인 + 체크포인트) | 전체 | - |
| 2026-07-19 | review 단계를 에이전트 팀 모드로 전환(하이브리드). 보안·성능 렌즈 팀원 추가 | dev-flow, dev-review, dev-reviewer, +dev-reviewer-security, +dev-reviewer-performance | 여러 관점 동시 교차검증으로 리뷰 품질 향상 |