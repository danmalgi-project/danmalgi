# AGENTS.md

danmalgi 모노레포에서 작업하는 에이전트를 위한 지침.

## 구조

```
danmalgi/
├── docs/                       # 프로젝트 문서 (docs/README.md 참고)
├── proto/                      # 클라이언트 공개 API proto 정의
├── backend/
│   ├── proto/                  # 서버 내부(private) proto 정의
│   ├── api/                    # API 서버 (Java 21, Spring Boot, Gradle)
│   ├── chat/                   # 채팅 서버 (Go)
│   ├── signaling/              # WebRTC 시그널링 서버 (Go)
│   └── scripts/                # 백엔드 공용 스크립트 (gen-proto.sh)
├── mobile/                     # 모바일 앱 소스
├── desktop/                    # 데스크톱 앱 소스
├── tool/                       # 개발 환경 점검·설치 도구 (devenv.py, requirements.toml)
└── .agents/skills/             # Codex·Claude Code 공용 skill
```

`desktop/`은 아직 비어 있다.
앱 소스는 루트의 `mobile/`, `desktop/`에 둔다. `docs/frontend/` 아래에는 문서만 둔다.

하위 프로젝트에 자체 지침 파일이 있으면 그쪽을 따른다. 예: `backend/signaling/AGENTS.md`

지침은 `AGENTS.md`에 쓴다. Codex는 `AGENTS.md`를, Claude Code는 `CLAUDE.md`를 읽으므로 같은 디렉터리의 `CLAUDE.md`에는 `@AGENTS.md` 한 줄과 Claude Code 전용 내용만 둔다. 루트와 `backend/{api,chat,signaling}`이 이 방식이다.

## 담당

영역별 담당자는 `README.md`의 "담당" 표에 있다. 다른 영역을 건드리는 변경은 그 담당자에게 리뷰를 요청한다. `proto/`는 공용이라 모두가 수정할 수 있다.

## 계약과 설계

- 기능 설계는 backend, mobile, desktop 세 쪽이 `docs/architect/`에서 제안 → 확인 → 수락 순서로 진행한다. 세 쪽 담당자가 모두 PR을 승인해야 수락이고, 수락된 뒤에 구현하며, 구현이 모두 끝나면 완료로 바꾼다. 절차는 `docs/architect/README.md`에 있다.
- 서버 사이에 걸친 설계는 api, chat, signaling 세 모듈이 `docs/backend/architect/`에서 같은 절차로 진행한다. 확인은 모듈 단위로 문서의 확인 표에 남긴다. 절차는 `docs/backend/architect/README.md`에 있다.
- 수락된 문서에 적히지 않은 동작에 기대지 않는다. 상대 쪽에 영향을 주는 변경은 설계 문서를 먼저 다시 제안한다.
- 설계 문서는 범위에 맞는 `architect/`에 둔다.
  - frontend ↔ backend, 시스템 전체 → `docs/architect/`
  - 백엔드 서버(api, chat, signaling) 사이 → `docs/backend/architect/`
  - 프론트엔드 앱(mobile, desktop)에 걸친 동작 → backend를 거치므로 `docs/architect/`. 두 앱이 함께 쓰는 디자인은 `docs/frontend/design/`
- 공개 API는 `proto/danmalgi`, 서버 내부 API는 `backend/proto/danmalgi`가 단일 소스다. 서비스 안에 proto 사본이나 서브모듈을 두지 않는다.
- proto를 바꾸면 같은 커밋에서 생성물도 갱신한다. Go 서버는 `backend/scripts/gen-proto.sh`로 각 서버의 `pkg/gen`을 다시 만들고(`--check`로 어긋남만 확인), api(Java)는 Gradle 빌드 때 생성된다.

## roadmap

`docs/roadmap/`은 버전별 목표 기능과 쪽별(backend, mobile, desktop, design) 진행 상황의 단일 기준이다. 버전마다 문서가 하나다(현재 `mvp.md`). 규칙 전문은 `docs/roadmap/README.md`에 있다.

- **기능 작업 PR에는 roadmap 갱신을 반드시 함께 넣는다.** 기능을 시작하거나, 작업 항목이 생기거나 끝나거나, 한 쪽 작업을 마무리하면 그 PR에서 진행 표의 상태와 기능 절의 체크리스트를 고친다. 갱신을 빠뜨린 채 작업을 끝내지 않고, 나중에 몰아서 고치지 않는다.
- **작업을 끝냈다고 보고하기 전에 roadmap 문서를 열어 확인한다.** 진행 표의 상태와 체크리스트가 이번 변경 뒤의 실제와 맞는지 보고, 어긋나면 고친 뒤 보고한다.
- **roadmap에 없는 기능은 구현하지 않는다.** 새 기능이나 범위 확대·축소는 먼저 roadmap에 추가·수정하는 PR을 올려 backend, mobile, desktop 담당자 모두의 리뷰를 받는다. 범위 밖 기능을 조용히 구현하지 않는다.
- 상태는 진행 표에만 적는다. 기능 절에 상태를 다시 적지 않는다.
- 자기 쪽 열과 작업 목록만 고친다. 다른 쪽 상태는 바꾸지 않는다. 다른 쪽에 할 일이 생기면 그 쪽 작업 목록에 항목을 추가할 수 있지만, 그 쪽 담당자를 PR 리뷰어로 지정한다.
- `완료`는 그 쪽의 이번 버전 작업을 마무리하는 PR에서 바꾼다. 작업이 남았으면 `진행`이다.
- 버그 수정·리팩터링·문서·도구처럼 기능 범위에 닿지 않는 작업은 진행 표를 고치지 않아도 된다. 다만 roadmap 체크리스트에 적힌 일이면 체크한다.
- 설계 문서(`docs/architect/`)의 상태가 바뀌거나 문서가 지워지면, 또는 GitHub 이슈가 닫히면, 그것을 링크한 roadmap 항목도 같은 PR에서 고친다.

## 브랜치와 버전

`docs/git-flow.md`를 따른다.

- 기능 추가는 `feature/<이름>`, 버그 수정은 `fix/<이름>`으로 `main`에서 따서 `main`으로 PR 한다.
- 릴리즈 기간에 그 릴리즈에 들어갈 수정은 `release/<버전>`으로 PR 한다.
- 버전은 SemVer(유의적 버전)를 따라 `MAJOR.MINOR.PATCH`로 쓰고, 저장소 전체에 하나만 둔다.
- 변경 내역은 루트 `CHANGELOG.md`의 `## Unreleased`에 적는다. 서비스별 CHANGELOG를 두지 않는다.
- 커밋 메시지는 한국어로 쓰고, 타입 접두어만 conventional 형식(`feat:`, `fix:`, `refactor:`, `test:`, `docs:`, `chore:`)으로 붙인다. 제목은 무엇을 했는지 한 줄로, 본문에는 왜 그렇게 했는지를 쓴다.
- 커밋과 push는 사용자가 요청할 때만 한다.

## 개발 환경과 skill

- 필요한 도구와 버전은 `tool/requirements.toml` 한 곳에 둔다. 버전은 가능하면 프로젝트 파일(`go.mod`, `build.gradle` 등)에서 읽게 해서, 그 파일이 바뀌면 요구 버전도 따라가게 한다.
- 프로젝트를 추가하거나 빌드 도구를 바꾸는 PR은 `tool/requirements.toml`도 함께 고친다. 빠뜨리면 `python tool/devenv.py check`가 "반영되지 않은 프로젝트"로 알리고 `python -m unittest discover -s tool`이 실패한다.
- skill 본문은 `.agents/skills/<이름>/SKILL.md`에 하나만 둔다. Codex는 이곳을 읽는다. Claude Code용 `.claude/skills/<이름>/SKILL.md`에는 같은 frontmatter와 본문을 가리키는 한 줄만 둔다. 두 곳의 frontmatter가 같은지는 `tool/test_skills.py`가 확인한다.
  - `setup`: 역할별 개발 환경 점검·설치
  - `onboard`: 처음 합류한 팀원 안내 (사용자 확인 → setup → 앱 이전 → 문서 작성(앱 README·AGENTS.md, docs, 루트 README·AGENTS.md) → 설계 참여)

## 작업 규칙

- 기능을 추가·수정·제거하면 관련 테스트를 같은 작업 단위로 함께 고친다. 테스트 갱신을 빠뜨린 채 작업을 끝내지 않는다.
- 기능 작업은 `docs/roadmap/`의 상태와 체크리스트 갱신까지가 한 작업이다. 기준은 위 "roadmap" 절을 따른다.
- 테스트가 깨지면 원인을 고친다. 단언을 약화시키거나 검사를 끄지 않는다.
- 돌리지 않은 검사를 돌렸다고 보고하지 않는다.
- 시크릿 값은 문서·커밋·코드 어디에도 쓰지 않는다. 키 이름까지만 쓴다. 로컬 시크릿 파일(`.env`, `application.yaml`, `firebase.json` 등)은 커밋하지 않는다.
- 서비스·앱별 규칙은 각 디렉터리의 `AGENTS.md`에 있다. 그 디렉터리에서 작업할 때는 그 파일을 먼저 읽는다.

## Windows 개발 환경

- 저장소가 `core.autocrlf=true`로 CRLF 체크아웃된다. 셸 스크립트(`.sh`)만 `.gitattributes`로 LF를 고정한다.
- Go 포맷 판정은 CRLF를 걷어낸 뒤 한다. 변경한 파일을 `tr -d '\r'`로 LF 정규화한 임시 사본에 `gofmt -l`을 건다. CRLF 파일에 바로 `gofmt -l`/`-d`를 걸면 손대지 않은 파일까지 걸리고 실제 위반(예: import 정렬)이 가려진다. 이 노이즈 때문에 저장소 전체를 재포맷하지 않는다.
- 한글 등 비ASCII 문자열이 든 PowerShell 스크립트(`.ps1`)는 UTF-8 BOM 포함으로 저장한다. BOM이 없으면 PowerShell 5.1이 시스템 코드페이지로 읽어 파싱에 실패한다.

## 문서

- 문서는 한국어로 쓴다. 코드 식별자와 기술 용어는 원문 그대로 둔다.
- 문서는 모두 루트 `docs/` 아래에 둔다. 서비스 디렉터리(`backend/api` 등)에는 `docs/`를 두지 않는다. 서버 문서는 `docs/backend/<서버>/`에 있다.
- 버그와 기술 부채는 GitHub Issues에 올린다. 저장소에 이슈 문서를 두지 않는다. 문서에서 가리킬 때는 이슈 URL로 링크한다.
- 해결은 남은 작업이 없는 상태다. 서버만 고쳐지고 클라이언트 전환이 남았으면 이슈를 닫지 않는다.
- 이슈를 해결하는 PR에서 닫는다(`Closes #번호`). 닫기 전에 오래 남길 지식(원인, 왜 그렇게 고쳤는지, 남겨 둔 빈틈)을 해당 서버·계약 문서로 옮기고, 그 이슈를 가리키던 링크와 빈틈 표의 행을 고친다.
- 버전별 목표 기능과 진행 상황은 `docs/roadmap/`에 있다. 갱신 규칙은 위 "roadmap" 절에 있다.
