# 긴 name으로 Register하면 pending 세션이 소모되는 문제

`Register`는 name과 tag의 길이를 INSERT 뒤에야 검사한다.
검사에서 실패해도 Redis의 pending 세션은 이미 지워져, 같은 토큰으로 다시 가입할 수 없다.

| 항목 | 내용 |
| --- | --- |
| 발견 | 2026-12-30 (docs/backend 재구성 중 코드 읽기) |
| 상태 | 미해결 |
| 위치 | `backend/api/.../auth/service/AuthService.java` (`registerUser`), `auth/grpc/validator/AuthGrpcValidator.java`, `user/domain/model/User.java` (`validate`) |

## 1. 증상

17자 이상의 닉네임으로 가입하면 `INVALID_ARGUMENT`가 난다. 닉네임을 줄여 다시 누르면 `UNAUTHENTICATED`가 난다. 로그인부터 다시 해야 한다.

## 2. 원인

1. `validateRegisterRequest`와 `VerifyNameAndTag`는 공백만 본다.
2. 컬럼 길이(name 32, tag 16)가 도메인 상한(name 16, tag 5)보다 크다. name 17~32자, tag 6~16자는 INSERT에 성공한다.
3. `registerUser`는 INSERT 뒤에 `pendingAuthStore.delete`와 `saveCompleted`를 부른다.
4. 그 뒤 `toPublicDomainUser`가 `User`를 만들면서 `UserValidateException`을 던진다.
5. `@Transactional`은 DB만 롤백한다. `RedisTemplate`에는 트랜잭션 지원을 켜지 않아 Redis 쓰기는 남는다.
6. 재시도는 완료 마커를 따라 유저를 찾는데, 그 유저는 롤백돼 없다. `PendingRegistrationNotFoundException`(`UNAUTHENTICATED`)이 난다.

## 3. 영향

- 앱의 닉네임 입력란에는 길이 제한이 없다(`register_step.dart`). 정상 사용에서 닿는다.
- 앱의 tag는 4자리로 자동 생성하므로 tag 쪽은 앱에서 닿지 않는다.
- 앱은 "가입에 실패했습니다."만 보여 줘 원인을 알 수 없다.
- 컬럼 길이까지 넘는 값(name 33자 이상)은 INSERT가 실패해 pending 세션이 남는다.

## 4. 재현

실행하지 않음, 코드로 추론.

1. 새 계정으로 `Authorization`을 불러 pending 토큰을 받는다.
2. 20자 nickname으로 `Register`를 부른다. `INVALID_ARGUMENT`가 난다.
3. 같은 토큰과 짧은 nickname으로 다시 부른다. `UNAUTHENTICATED`가 난다.

## 5. 해결 방향 (제안)

1. `registerUser`가 Redis나 DB를 건드리기 전에 도메인 길이 규칙을 검사한다. 상한은 `User`의 상수 하나를 쓴다.
2. `VerifyNameAndTag`도 같은 규칙으로 거절한다.
3. pending 삭제와 완료 마커 기록은 커밋 뒤(`afterCommit`)로 옮기는 것을 검토한다. 커밋이 실패해도 같은 문제가 생긴다.
4. 앱 입력란에 16자 제한을 둔다.
5. 회귀 테스트를 추가한다. 17자 name은 `INVALID_ARGUMENT`를 내고 pending 세션이 남아야 한다.

## 6. 함께 볼 문서

- [auth-and-identity.md](../backend/api/auth-and-identity.md#register의-멱등성)
