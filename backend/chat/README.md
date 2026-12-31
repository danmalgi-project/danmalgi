# backend/chat

danmalgi의 Go 채팅 서버. `chat.v1.ChatService`(앱)와 `chat_store.v1.ChatStoreService`(api)를 gRPC로 제공하고 HTTP `/health`를 연다. 설계와 동작은 [docs/backend/chat](../../docs/backend/chat/README.md)에 있다.

## 구조

| 경로 | 내용 |
| --- | --- |
| `cmd/chat` | 진입점. `.env`를 읽고 fx 모듈을 조립해 gRPC 서비스를 등록한다 |
| `internal/handler` | gRPC 핸들러와 `mapper` |
| `internal/usecase` | 비즈니스 로직 |
| `internal/repository` | 메시지, 읽은 위치, presence, 파일 저장 |
| `internal/domain` | 도메인 타입과 규칙 |
| `internal/manager` | 실시간 전달 큐 |
| `internal/server` | gRPC 서버, health, 종료 훅. `middleware`에 인증과 로깅 |
| `internal/client` | api의 internal 서비스 클라이언트 |
| `internal/db`, `internal/redis`, `internal/r2`, `internal/fcm` | Cassandra, Redis, R2, FCM 연결 |
| `pkg/gen` | proto 생성물 |
| `pkg` (그 밖) | 로깅, ID 생성, 파일·이미지 처리 같은 유틸리티 |

## 빌드와 실행

### 전제 조건

- `go.mod`의 버전 이상인 Go와 C 컴파일러(cgo), 또는 Docker
- Cassandra([`erd.cql`](erd.cql)을 적용한 keyspace), Redis, api 서버
- Firebase 서비스 계정 키 파일. 없으면 기동이 실패한다
- 첨부를 쓰려면 Cloudflare R2 자격 증명

`.env.example`을 `.env`로 복사해 값을 채운다.

### 로컬

```bash
go run ./cmd/chat
```

### Docker

키 파일은 이미지에 넣지 않고 마운트한다. `-p`의 포트는 `SERVER_PORT`, `HEALTH_PORT`와 맞춘다.

```bash
docker build -t danmalgi-chat-server .

docker run -p 8082:8082 -p 8091:8091 --env-file .env \
  -v "$PWD/firebase.json:/secrets/firebase.json:ro" \
  -e FIREBASE_CREDENTIALS_FILE=/secrets/firebase.json \
  danmalgi-chat-server
```

## 환경 변수

예시는 [`.env.example`](.env.example)에 있다. 코드에 기본값이 있는 것은 `LOG_DIR`과 `FIREBASE_CREDENTIALS_FILE`뿐이다.

| 변수 | 설명 |
| --- | --- |
| `SERVER_PORT` | gRPC 포트 |
| `HEALTH_PORT` | `/health` 포트 |
| `TLS` | `true` 또는 `false`. 비우면 기동이 실패한다 |
| `TLS_CERT`, `TLS_KEY` | `TLS`가 `true`일 때 인증서와 키 파일 경로 |
| `LOG_DIR` | 로그 디렉터리. 비우면 `<프로젝트 루트>/logs`. info·error 로그를 날짜별 파일과 표준 출력에 함께 쓴다. `log.Printf`로 남기는 로그(FCM·presence 실패 등)는 파일에 남지 않고 stderr로 나간다 |
| `JWT_SECRET` | 유저 JWT 검증 키. api의 `jwt.secret`과 같아야 한다 |
| `SERVICE_JWT_SECRET` | api → chat 호출의 JWT 검증 키 ([api-chat.md](../../docs/backend/architect/api-chat.md)) |
| `CASSANDRA_HOST`, `CASSANDRA_PORT`, `CASSANDRA_KEYSPACE` | Cassandra 접속. `CASSANDRA_PORT`를 비우면 기동이 실패한다 |
| `REDIS_HOST`, `REDIS_PORT` | Redis 접속 |
| `API_SERVER_HOST`, `API_SERVER_PORT` | api 서버의 gRPC 주소 |
| `FIREBASE_CREDENTIALS_FILE` | Firebase 서비스 계정 키 파일 경로. 비우면 `<프로젝트 루트>/firebase.json` |
| `R2_ACCOUNT_ID`, `R2_ACCESS_KEY_ID`, `R2_SECRET_ACCESS_KEY`, `R2_BUCKET_NAME` | 첨부를 저장하는 R2 |

## 함께 볼 문서

- [docs/backend/chat](../../docs/backend/chat/README.md): 설계, 동작, 빈틈
- [AGENTS.md](AGENTS.md): 명령과 코드 규약
- [proto-workflow.md](../../docs/backend/architect/proto-workflow.md): proto와 생성물
