<div align="center">

# danmalgi

**친구와 메시지를 주고받고, 음성·영상으로 통화하는 메신저**

![Java](https://img.shields.io/badge/Java-21-007396?logo=openjdk&logoColor=white)
![Spring Boot](https://img.shields.io/badge/Spring_Boot-4.0-6DB33F?logo=springboot&logoColor=white)
![Go](https://img.shields.io/badge/Go-1.24-00ADD8?logo=go&logoColor=white)
![gRPC](https://img.shields.io/badge/gRPC-protobuf-244c5a?logo=google&logoColor=white)
![WebRTC](https://img.shields.io/badge/WebRTC-pion-333333?logo=webrtc&logoColor=white)

[기능](#기능) · [아키텍처](#아키텍처) · [기술 스택](#기술-스택) · [시작하기](#시작하기) · [문서](#문서) · [협업 규칙](#협업-규칙) · [담당](#담당)

</div>

## 기능

| 기능 | 내용 | 공개 API |
| --- | --- | --- |
| 계정 | 회원가입, 로그인, 프로필, 이름·태그 확인, 유저 검색 | `auth.v1`, `user.v1` |
| 친구 | 친구 요청 보내기·받기·수락, 친구 목록 | `relationship.v1`, `friend.v1` |
| DM | 1:1·그룹 채널 생성과 관리, 채널 이미지 | `dm.v1` |
| 채팅 | 메시지 송수신 스트림, 수정·삭제, 이전 메시지 조회, 읽음 표시와 안 읽은 수 | `chat.v1` |
| 통화 | WebRTC 음성·영상 통화 (SFU) | `signaling.v1` |
| 푸시 | 앱이 꺼져 있을 때 FCM으로 새 메시지 알림 | `auth.v1` (`UpsertFcmToken`) |

## 아키텍처

앱은 세 서버에 각각 붙습니다. 채팅은 chat, 통화는 signaling, 그 밖의 모든 API는 api가 맡습니다.
서버끼리는 내부 gRPC(`backend/proto`)로 필요한 데이터를 주고받습니다.

```mermaid
flowchart TB
    App["📱 mobile · 🖥️ desktop"]

    subgraph BE["backend"]
        API["<b>api</b><br/>계정 · 관계 · 채널"]
        CHAT["<b>chat</b><br/>메시지 · 푸시"]
        RTC["<b>signaling</b><br/>음성·영상 통화"]
    end

    PG[("PostgreSQL")]
    RD[("Redis")]
    CS[("Cassandra")]
    R2[("Cloudflare R2")]
    FCM["FCM"]

    App -->|"gRPC + JWT"| API
    App -->|"메시지 스트림"| CHAT
    App -->|"시그널링 스트림"| RTC

    CHAT -->|"user_store · dm_store · device_store"| API
    RTC -->|"internal gRPC"| API
    API -->|"chat_store"| CHAT

    API --- PG & RD & R2
    CHAT --- CS & RD & R2
    CHAT --> FCM
```

서버별 책임 경계는 [`docs/backend/api/01-foundation/system-architecture.md`](docs/backend/api/01-foundation/system-architecture.md)에 자세히 있습니다.

## 기술 스택

| 영역 | 스택 |
| --- | --- |
| api | Java 21, Spring Boot 4, Spring gRPC, Gradle, PostgreSQL, Redis, R2(S3 호환) |
| chat | Go 1.24, uber-go/fx, Cassandra, Redis, R2, Firebase Cloud Messaging |
| signaling | Go 1.24, uber-go/fx, pion/webrtc, Redis |
| API 계약 | Protocol Buffers, gRPC |
| mobile | Flutter(Dart), Riverpod, go_router, gRPC, flutter_webrtc, Firebase Cloud Messaging |
| desktop | 준비 중 |

## 프로젝트 구조

```
danmalgi/
├── docs/                       # 프로젝트 문서
│   ├── architect/              # 전체 설계, frontend ↔ backend 계약
│   ├── backend/                # 백엔드 설계 (architect, api, chat, signaling)
│   ├── frontend/               # 프론트엔드 문서 (design, mobile, desktop)
│   └── issue/                  # 이슈 기록, template/에 작성용 템플릿
├── proto/                      # 클라이언트 공개 API proto 정의
├── backend/
│   ├── proto/                  # 서버 내부(private) proto 정의
│   ├── api/                    # API 서버 (Java 21, Spring Boot, Gradle)
│   ├── chat/                   # 채팅 서버 (Go)
│   ├── signaling/              # WebRTC 시그널링 서버 (Go)
│   └── scripts/                # 백엔드 공용 스크립트 (gen-proto.sh: proto → Go 코드 생성)
├── mobile/                     # 모바일 앱 소스
├── desktop/                    # 데스크톱 앱 소스
└── CHANGELOG.md                # 저장소 전체 변경 기록
```

## 시작하기

```sh
git clone https://github.com/danmalgi-project/danmalgi.git
cd danmalgi
```

서버마다 실행 방법이 다릅니다. 각 서버의 README를 따르세요.

| 서버 | 실행 방법 |
| --- | --- |
| api | [`backend/api/README.md`](backend/api/README.md) |
| chat | [`backend/chat/README.md`](backend/chat/README.md) |
| signaling | [`backend/signaling/README.md`](backend/signaling/README.md) |

proto를 고친 뒤에는 Go 서버의 생성 코드를 다시 만듭니다. api는 Gradle 빌드 때 자동으로 생성합니다.

```sh
backend/scripts/gen-proto.sh
```

## 문서

| 문서 | 내용 |
| --- | --- |
| [`docs/`](docs/README.md) | 문서 전체 안내 |
| [`docs/architect/`](docs/architect/README.md) | backend·mobile·desktop이 함께 정하는 기능 설계와 계약 |
| [`docs/backend/`](docs/backend/README.md) | 백엔드 설계와 서버별 문서 |
| [`docs/frontend/`](docs/frontend/README.md) | 두 앱 공통 디자인과 앱별 문서 |
| [`docs/git-flow.md`](docs/git-flow.md) | 브랜치, 버전, 변경 기록 규칙 |
| [`CHANGELOG.md`](CHANGELOG.md) | 변경 기록 |

## 협업 규칙

- **설계는 제안 → 확인 → 수락 순서로 정합니다.** 기능 설계는 backend, mobile, desktop 세 쪽이 [`docs/architect/`](docs/architect/README.md)에서, 서버 간 설계는 api, chat, signaling 세 모듈이 [`docs/backend/architect/`](docs/backend/architect/README.md)에서 진행합니다. 수락된 뒤에 구현하고, 상대에게 영향을 주는 변경은 설계 문서를 다시 제안하는 것부터 시작합니다.
- **proto는 한 곳에만 둡니다.** 공개 API는 `proto/`, 서버 내부 API는 `backend/proto/`가 단일 소스입니다. 사본을 따로 두지 않습니다.
- **브랜치는 `main`에서 땁니다.** 기능은 `feature/<이름>`, 버그 수정은 `fix/<이름>`으로 만들어 `main`에 PR 합니다. 자세한 규칙은 [`docs/git-flow.md`](docs/git-flow.md)에 있습니다.
- **다른 영역을 건드리면 담당자에게 리뷰를 요청합니다.**

## 담당

| 영역 | 담당 | 경로 |
| --- | --- | --- |
| backend (api, chat, signaling) | 오해수 [@haesuo566](https://github.com/haesuo566) | `backend/`, `docs/backend/` |
| frontend/mobile, 디자인 | 김지훈 [@librehyangSu](https://github.com/librehyangSu) | `mobile/`, `docs/frontend/mobile/`, `docs/frontend/design/` |
| frontend/desktop, 디자인 | 박영인 [@0in2](https://github.com/0in2) | `desktop/`, `docs/frontend/desktop/`, `docs/frontend/design/` |
| proto | 공용 | `proto/` |
