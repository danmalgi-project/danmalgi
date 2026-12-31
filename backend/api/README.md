# danmalgi-backend

Spring gRPC 기반 API 서버입니다. 설계 문서는 [`docs/backend/api/`](../../docs/backend/api/README.md), 코드 규칙은 [AGENTS.md](AGENTS.md)에 있습니다.

- **Java 21**
- **Spring Boot 4.0.3**
- **Spring gRPC 1.0.2**
- **PostgreSQL** / **Redis** / **Cloudflare R2**

---

## 실행 환경 구성

### PostgreSQL

```bash
docker run -d \
  --name postgres \
  -p 5432:5432 \
  -e POSTGRES_DB=mydb \
  -e POSTGRES_USER=myuser \
  -e POSTGRES_PASSWORD=mypassword \
  postgres:latest
```

### Redis

```bash
docker run -d \
  --name redis \
  -p 6379:6379 \
  redis:7-alpine
```

---

## 애플리케이션 빌드 및 실행

### Docker 이미지 빌드

```bash
docker build -f backend/api/Dockerfile -t danmalgi-backend:latest .   # 저장소 루트에서 실행
```

### Docker 컨테이너 실행

```bash
docker run -d \
  --name danmalgi-backend \
  -p 8080:8080 \
  -e SPRING_DATASOURCE_URL=jdbc:postgresql://<DB_HOST>:5432/mydb \
  -e SPRING_DATASOURCE_USERNAME=myuser \
  -e SPRING_DATASOURCE_PASSWORD=mypassword \
  -e SPRING_DATA_REDIS_HOST=<REDIS_HOST> \
  -e SPRING_DATA_REDIS_PORT=6379 \
  -e SPRING_DATA_REDIS_PASSWORD=<REDIS_PASSWORD> \
  -e JWT_SECRET=<JWT_SECRET> \
  -e R2_ENDPOINT=<R2_ENDPOINT> \
  -e R2_ACCESS_KEY_ID=<R2_ACCESS_KEY_ID> \
  -e R2_SECRET_ACCESS_KEY=<R2_SECRET_ACCESS_KEY> \
  -e R2_BUCKET=<R2_BUCKET> \
  danmalgi-backend:latest
```

> 로컬에서 Docker로 실행 중인 PostgreSQL/Redis에 접근할 경우 `<DB_HOST>`, `<REDIS_HOST>` 자리에 호스트 머신 IP(예: `host.docker.internal` 또는 `172.29.144.1`)를 입력하세요.
> 위 예시는 일부 키만 보여 줍니다. 아래 "필수 키"가 모두 채워져야 기동합니다.

---

## 설정

`src/main/resources/application-example.yaml`을 복사해 `application.yaml`을 만들고 값을 채웁니다. `application.yaml`은 커밋하지 않습니다.

### 필수 키

아래 키는 기본값이 없어 비어 있으면 기동에 실패합니다.

| 키 | 설명 |
| --- | --- |
| `jwt.secret` | JWT(HS256) 서명 키. 32바이트 이상이어야 합니다. 짧을 때의 동작은 [auth-and-identity.md](../../docs/backend/api/auth-and-identity.md#jwt)에 있습니다 |
| `spring.datasource.*` | PostgreSQL 접속 정보 |
| `spring.data.redis.*` | Redis 접속 정보 |
| `r2.endpoint`, `r2.access-key-id`, `r2.secret-access-key`, `r2.bucket` | R2 접속 정보 |
| `r2.public-base-url` | 프로필 이미지 public URL의 기준 주소(custom domain). 빈 문자열이어도 기동이 막힙니다 |
| `spring.grpc.client.channels.chat-server.address` | chat 서버 gRPC 주소 |
| `oauth.apple.audiences`, `oauth.google.audiences` | idToken `aud` 허용 목록(콤마 구분) |
| `oauth.apple.team-id`, `oauth.apple.key-id`, `oauth.apple.private-key` | Apple code 교환용 client_secret 서명 키 |
| `oauth.apple.web-client-id`, `oauth.apple.redirect-uri` | Android 웹 플로우(Services ID) code 교환용 |
| `crypto.credential-key` | refresh token 암호화 키 (base64로 인코딩한 32바이트). 바꾸면 기존 암호문을 풀 수 없습니다 |
| `auth.interceptor.enable` | `true`면 gRPC Reflection 호출을 인증 없이 통과시킵니다. 인증 인터셉터 자체를 끄는 키가 아닙니다 |

### 선택 키

| 키 | 기본값 | 설명 |
| --- | --- | --- |
| `oauth.apple.nonce-required` | `false` | `true`면 `raw_nonce` 없는 Apple 로그인을 거절합니다 |
| `oauth.apple.local.base-url` | `http://127.0.0.1:9099` | `local` 프로필에서 Apple 호출을 돌릴 가짜 서버 주소 |
| `spring.grpc.server.port` | `8080` | gRPC 서버 포트 |
| `spring.grpc.server.reflection.enabled` | | gRPC Reflection 활성화 여부 |
| `spring.jpa.hibernate.ddl-auto` | | 운영은 `update`입니다. 한계는 [overview.md](../../docs/backend/api/overview.md#ddl-auto-update의-한계) |
| `spring.cache.type` | | `redis` |

---

## 로컬에서 Apple 로그인 돌려 보기

Apple Developer 계정이 없어도 가짜 Apple 서버를 띄우면 Apple 로그인 RPC를 끝까지 호출할 수 있습니다.
서버가 Apple로 보내는 HTTP는 JWKS 조회와 토큰 교환 두 개뿐이고, id_token 클레임은 직접 만들 수 있습니다.

1. `local` 프로필로 띄웁니다(`--spring.profiles.active=local`). 이 프로필에서는 `appleid.apple.com`으로 나가는 요청의 호스트가 `oauth.apple.local.base-url`로 바뀝니다. Google 요청은 바뀌지 않습니다.
2. 가짜 서버는 `/auth/keys`(JWKS)와 `/auth/token`(code 교환)을 흉내 내야 합니다. refresh token이 필요 없어도 토큰 엔드포인트는 필요합니다. 신규 가입은 code 교환이 실패하면 막히기 때문입니다.
3. 교환 응답 id_token의 `sub`는 로그인 idToken의 `sub`와 같아야 합니다. `aud`는 `oauth.apple.audiences`에 넣은 값이어야 합니다.

기동 때 `LOCAL PROFILE: Apple 호출을 ... 로 돌립니다` WARN 로그가 남습니다. 운영에서 이 로그가 보이면 즉시 중단합니다.
이 프로필로 띄운 서버에는 실제 앱을 붙이지 않습니다. 진짜 Apple idToken은 가짜 JWKS로 검증되지 않아 전부 거절됩니다.
가짜 서버 스크립트는 저장소에 없습니다(`LocalAppleRestOperationsConfig` Javadoc이 가리키는 `scripts/fake-apple.py`는 없는 파일입니다).
Apple 주소를 설정으로 바꾸지 않고 이렇게 우회하는 이유는 [auth-and-identity.md](../../docs/backend/api/auth-and-identity.md#apple-주소를-설정으로-바꿀-수-없는-이유)에 있습니다.
