<details>
<summary>English</summary>

# Danmalgi Chat Server

This is a chat server written in Go. It uses gRPC for communication and is built using the `fx` framework for dependency injection. The server exposes a chat service and a health check endpoint.

## Project Architecture

The project follows a clean architecture pattern, separating concerns into different layers:

-   **`pkg/gen`**: Go code generated from the monorepo proto (`proto/danmalgi`, `backend/proto/danmalgi`) by `backend/scripts/gen-proto.sh`.
-   **`cmd/chat/main.go`**: The entry point of the application. It initializes the `fx` application, registers all the dependencies, and starts the gRPC server.
-   **`internal/client`**: Contains clients for calling other internal gRPC services.
-   **`internal/handler`**: Contains the gRPC handlers. These handlers are responsible for receiving gRPC requests, validating them, calling the appropriate use cases, and sending back the responses.
-   **`internal/usecase`**: Contains the business logic of the application. The use cases orchestrate the flow of data between the repositories and other services.
-   **`internal/repository`**: Responsible for data access. It abstracts the database interactions and provides a clean interface to the use cases.
-   **`internal/domain`**: Defines the core domain models and interfaces of the application.
-   **`internal/manager`**: Contains managers for handling real-time aspects of the chat, such as managing message queues for connected users.
-   **`internal/infra`**: Manages connections to external infrastructure like databases (Cassandra, Redis) and services (FCM).
-   **`internal/middleware`**: Contains gRPC interceptors for cross-cutting concerns like authentication, logging, and error handling.
-   **`pkg`**: Contains shared packages and utilities, such as logging and ID generation.

## Building and Running

### Prerequisites

-   Go 1.24 or later
-   Docker

### Running with Docker

The easiest way to run the server is using Docker.

```bash
# Build the docker image
docker build -t danmalgi-chat-server .

# Run the docker container (firebase.json is not in the image; mount it)
docker run -p 8080:8080 -p 9090:9090 --env-file .env \
  -v "$PWD/firebase.json:/secrets/firebase.json:ro" \
  -e FIREBASE_CREDENTIALS_FILE=/secrets/firebase.json \
  danmalgi-chat-server
```

The gRPC server will be available on port `8080` (configurable via `SERVER_PORT`) and the health check/monitoring endpoint will be on port `9090` (configurable via `HEALTH_PORT`).

### Running locally

To run the server locally, you can use the following command:

```bash
go run cmd/chat/main.go
```

## Development Conventions

-   The project uses the `fx` framework for dependency injection. Modules are used to organize dependencies.
-   gRPC services are defined in the monorepo proto (`proto/danmalgi`, `backend/proto/danmalgi`).
-   Handlers are responsible for handling gRPC requests and responses.
-   Usecases contain the business logic.
-   Repositories are used for database operations.
-   The project uses `gocql` for Cassandra access and `go-redis` for Redis.
-   The project uses `godotenv` to manage environment variables. Make sure to create a `.env` file in the root of the project with the necessary values.

## Environment Variables

| Variable | Description | Example |
|---|---|---|
| `SERVER_PORT` | The port for the main gRPC server. | `8082` |
| `SERVER_DEBUG` | Toggles debug mode. | `false` |
| `TLS` | Enables or disables TLS for the server. | `false` |
| `HEALTH_PORT` | The port for the health check endpoint. | `8091` |
| `JWT_SECRET` | Secret key for signing and verifying JWTs. | `your-secret-key` |
| `CASSANDRA_HOST`| Hostname for the Cassandra database. | `127.0.0.1` |
| `CASSANDRA_PORT`| Port for the Cassandra database. | `9042` |
| `CASSANDRA_KEYSPACE`| Keyspace to use in Cassandra. | `danmalgi` |
| `REDIS_HOST` | Hostname for the Redis server. | `127.0.0.1` |
| `REDIS_PORT` | Port for the Redis server. | `6379` |
| `API_SERVER_HOST`| Hostname for the internal API server (e.g., user service). | `localhost` |
| `API_SERVER_PORT`| Port for the internal API server. | `8080` |

</details>

<details>
<summary>한국어</summary>

# Danmalgi 채팅 서버

이것은 Go로 작성된 채팅 서버입니다. gRPC를 사용하여 통신하며 의존성 주입을 위해 `fx` 프레임워크를 사용하여 빌드되었습니다. 서버는 채팅 서비스와 상태 확인 엔드포인트를 노출합니다.

## 프로젝트 아키텍처

이 프로젝트는 클린 아키텍처 패턴을 따르며, 관심사를 여러 계층으로 분리합니다:

-   **`pkg/gen`**: 모노레포 proto(`proto/danmalgi`, `backend/proto/danmalgi`)에서 `backend/scripts/gen-proto.sh`로 생성한 Go 코드입니다.
-   **`cmd/chat/main.go`**: 애플리케이션의 진입점입니다. `fx` 애플리케이션을 초기화하고 모든 종속성을 등록하며 gRPC 서버를 시작합니다.
-   **`internal/client`**: 다른 내부 gRPC 서비스를 호출하기 위한 클라이언트를 포함합니다.
-   **`internal/handler`**: gRPC 핸들러를 포함합니다. 이 핸들러는 gRPC 요청을 수신하고, 유효성을 검사하며, 적절한 유스케이스를 호출하고, 응답을 다시 보내는 역할을 합니다.
-   **`internal/usecase`**: 애플리케이션의 비즈니스 로직을 포함합니다. 유스케이스는 리포지토리와 다른 서비스 간의 데이터 흐름을 조율합니다.
-   **`internal/repository`**: 데이터 액세스를 담당합니다. 데이터베이스 상호 작용을 추상화하고 유스케이스에 깔끔한 인터페이스를 제공합니다.
-   **`internal/domain`**: 애플리케이션의 핵심 도메인 모델과 인터페이스를 정의합니다.
-   **`internal/manager`**: 연결된 사용자를 위한 메시지 큐 관리 등 채팅의 실시간 측면을 처리하는 매니저를 포함합니다.
-   **`internal/infra`**: 데이터베이스(Cassandra, Redis) 및 서비스(FCM)와 같은 외부 인프라와의 연결을 관리합니다.
-   **`internal/middleware`**: 인증, 로깅, 오류 처리와 같은 횡단 관심사를 위한 gRPC 인터셉터를 포함합니다.
-   **`pkg`**: 로깅 및 ID 생성과 같은 공유 패키지 및 유틸리티를 포함합니다.

## 빌드 및 실행

### 전제 조건

-   Go 1.24 이상
-   Docker

### Docker로 실행하기

서버를 실행하는 가장 쉬운 방법은 Docker를 사용하는 것입니다.

```bash
# 도커 이미지 빌드
docker build -t danmalgi-chat-server .

# 도커 컨테이너 실행 (firebase.json 은 이미지에 없으므로 마운트한다)
docker run -p 8080:8080 -p 9090:9090 --env-file .env \
  -v "$PWD/firebase.json:/secrets/firebase.json:ro" \
  -e FIREBASE_CREDENTIALS_FILE=/secrets/firebase.json \
  danmalgi-chat-server
```

gRPC 서버는 `8080` 포트(`SERVER_PORT`로 설정 가능)에서, 상태 확인/모니터링 엔드포인트는 `9090` 포트(`HEALTH_PORT`로 설정 가능)에서 사용할 수 있습니다.

### 로컬에서 실행하기

로컬에서 서버를 실행하려면 다음 명령을 사용할 수 있습니다.

```bash
go run cmd/chat/main.go
```

## 개발 컨벤션

-   이 프로젝트는 의존성 주입을 위해 `fx` 프레임워크를 사용합니다. 모듈은 종속성을 구성하는 데 사용됩니다.
-   gRPC 서비스는 모노레포 proto(`proto/danmalgi`, `backend/proto/danmalgi`)에 정의되어 있습니다.
-   핸들러는 gRPC 요청 및 응답 처리를 담당합니다.
-   유스케이스에는 비즈니스 로직이 포함됩니다.
-   리포지토리는 데이터베이스 작업에 사용됩니다.
-   이 프로젝트는 Cassandra 접근을 위해 `gocql`을, Redis를 위해 `go-redis`를 사용합니다.
-   이 프로젝트는 환경 변수를 관리하기 위해 `godotenv`를 사용합니다. 프로젝트 루트에 필요한 값을 포함하는 `.env` 파일을 만들어야 합니다.

## 환경 변수

| 변수명 | 설명 | 예시 |
|---|---|---|
| `SERVER_PORT` | 메인 gRPC 서버 포트 | `8082` |
| `SERVER_DEBUG` | 디버그 모드 활성화 여부 | `false` |
| `TLS` | TLS 활성화 여부 | `false` |
| `HEALTH_PORT` | Health check 엔드포인트 포트 | `8091` |
| `JWT_SECRET` | JWT 서명 및 검증을 위한 비밀 키 | `your-secret-key` |
| `CASSANDRA_HOST`| Cassandra 데이터베이스 호스트 | `127.0.0.1` |
| `CASSANDRA_PORT`| Cassandra 데이터베이스 포트 | `9042` |
| `CASSANDRA_KEYSPACE`| 사용할 Cassandra 키스페이스 | `danmalgi` |
| `REDIS_HOST` | Redis 서버 호스트 | `127.0.0.1` |
| `REDIS_PORT` | Redis 서버 포트 | `6379` |
| `API_SERVER_HOST`| 내부 API 서버(예: 유저 서비스) 호스트 | `localhost` |
| `API_SERVER_PORT`| 내부 API 서버 포트 | `8080` |

</details>
