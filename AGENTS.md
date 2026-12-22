# AGENTS.md

danmalgi 모노레포에서 작업하는 에이전트를 위한 지침.

## 구조

```
danmalgi/
├── docs/                       # 프로젝트 문서 (docs/README.md 참고)
├── proto/                      # 클라이언트 공개 API proto 정의
├── backend/
│   ├── proto/                  # 서버 내부(private) proto 정의
│   ├── scripts/                # 백엔드 공용 스크립트 (gen-proto.sh)
│   └── danmalgi_signaling/     # WebRTC 시그널링 서버 (Go)
├── mobile/                     # 모바일 앱 소스
└── desktop/                    # 데스크톱 앱 소스
```

chat, api 서버는 아직 없고, `mobile/`, `desktop/`은 비어 있다.
앱 소스는 루트의 `mobile/`, `desktop/`에 둔다. `docs/frontend/` 아래에는 문서만 둔다.

하위 프로젝트에 자체 지침 파일이 있으면 그쪽을 따른다. 예: `backend/danmalgi_signaling/CLAUDE.md`

## 담당

영역별 담당자는 `README.md`의 "담당" 표에 있다. 다른 영역을 건드리는 변경은 그 담당자에게 리뷰를 요청한다. `proto/`는 공용이라 모두가 수정할 수 있다.

## 계약과 설계

- frontend와 backend는 `docs/architect/`의 계약을 통해 협업한다. 계약에 적히지 않은 동작에 기대지 않는다.
- 상대 쪽에 영향을 주는 변경은 계약 문서를 먼저 고친다.
- 설계 문서는 범위에 맞는 `architect/`에 둔다.
  - frontend ↔ backend, 시스템 전체 → `docs/architect/`
  - 백엔드 서버(api, chat, signaling) 사이 → `docs/backend/architect/`
  - 프론트엔드 앱(mobile, desktop) 사이 → `docs/frontend/architect/`
- 공개 API는 `proto/danmalgi`, 서버 내부 API는 `backend/proto/danmalgi`가 단일 소스다. 서비스 안에 proto 사본이나 서브모듈을 두지 않는다.
- proto를 바꾸면 같은 커밋에서 생성물도 갱신한다. Go 서버는 `backend/scripts/gen-proto.sh`로 각 서버의 `pkg/gen`을 다시 만들고(`--check`로 어긋남만 확인), api(Java)는 Gradle 빌드 때 생성된다.

## 브랜치와 버전

`docs/git-flow.md`를 따른다.

- 기능 추가는 `feature/<이름>`, 버그 수정은 `fix/<이름>`으로 `main`에서 따서 `main`으로 PR 한다.
- 릴리즈 기간에 그 릴리즈에 들어갈 수정은 `release/<버전>`으로 PR 한다.
- 버전은 `MAJOR.MINOR.PATCH`.

## 문서

- 문서는 한국어로 쓴다. 코드 식별자와 기술 용어는 원문 그대로 둔다.
- 이슈 기록은 `docs/issue/`에, 템플릿은 `docs/issue/template/`에 있다.
