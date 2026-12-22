# danmalgi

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

## 담당

| 영역 | 담당 | 경로 |
| --- | --- | --- |
| backend (api, chat, signaling) | 오해수 [@haesuo566](https://github.com/haesuo566) | `backend/`, `docs/backend/` |
| frontend/mobile, 디자인 | 김지훈 [@librehyangSu](https://github.com/librehyangSu) | `mobile/`, `docs/frontend/mobile/`, `docs/frontend/design/` |
| frontend/desktop, 디자인 | 박영인 [@0in2](https://github.com/0in2) | `desktop/`, `docs/frontend/desktop/`, `docs/frontend/design/` |
| proto | 공용 | `proto/` |
