---
name: onboard
description: danmalgi 모노레포에 처음 합류한 팀원을 안내한다. 사용자가 누구인지 README.md 담당 표로 확인하고, 개발 환경을 구성한 뒤, 역할에 맞는 초기 작업(mobile·desktop 앱 이전, 앱 README·AGENTS.md·docs 문서 작성)을 저장소 상태에 따라 이어서 진행한다. "온보딩", "처음 시작", "프로젝트 가이드", "뭐부터 하면 돼" 요청에 쓴다.
---

# onboard

팀원이 이 저장소에서 처음 해야 할 일을 순서대로 안내한다. 어디까지 했는지는 따로 기록하지 않는다. 실행할 때마다 저장소 상태를 보고 다음 단계를 고르므로, 중간에 끊겨도 다시 실행하면 이어진다.

시작하기 전에 `AGENTS.md`와 `docs/git-flow.md`를 읽는다. 커밋, push, PR은 사용자가 요청할 때만 한다.

## 1. 누구인지 확인

`python tool/devenv.py whoami`를 실행해 README.md 담당 표에서 이름과 역할을 찾는다. 사용자에게 "○○님, ○○ 담당이 맞나요?"라고 확인한다. 찾지 못했거나 틀리면 이름과 역할을 묻는다.

| 역할 | 앱 소스 | 문서 | 이전할 원본 저장소 |
| --- | --- | --- | --- |
| mobile | `mobile/` | `docs/frontend/mobile/` | `danmalgi-project/danmalgi-mobile` (Flutter) |
| desktop | `desktop/` | `docs/frontend/desktop/` | `danmalgi-project/danmalgi_win` (Electron, React, TypeScript) |
| backend | `backend/` | `docs/backend/` | 이전 완료 |

## 2. 개발 환경

`.agents/skills/setup/SKILL.md`를 읽고 그 순서대로 진행한다. 1단계에서 확인한 역할을 그대로 넘긴다. 필수 도구가 갖춰지지 않으면 3단계로 가지 않는다.

## 3. 다음 단계 고르기

아래에서 처음으로 조건이 맞는 단계를 진행한다. 그 단계를 마치면 다음 단계로 갈지 사용자에게 묻는다.

| 조건 | 단계 |
| --- | --- |
| 역할이 backend | 4. backend 안내 |
| 앱 디렉터리에 `.gitkeep`밖에 없음 | 5. 앱 이전 (진행 중인 이전이 있으면 그쪽 안내) |
| `<앱>/AGENTS.md`가 없거나 `docs/frontend/<앱>/README.md`에 "실행" 절이 없음 | 6. 문서 작성 |
| 그 외 | 7. 설계 참여 |

## 4. backend 안내

backend는 이미 모노레포로 옮겨져 있다. `docs/backend/README.md`와 `docs/backend/architect/README.md`를 짧게 요약해 주고, `CHANGELOG.md`의 Unreleased와 `docs/issue/`에 열린 이슈를 알려 준다.

## 5. 앱 이전

원본 저장소의 앱을 `<앱>/`으로 옮긴다. backend를 옮길 때와 같은 기준을 따른다. git 이력은 가져오지 않는 것이 기본이다. 담당자가 이력을 남기고 싶어 하면 그 방식을 따르되, 아래 기준은 똑같이 적용한다.

0. **진행 중인 이전 확인.** `gh pr list --state open --search "<앱>"`와 `git branch -r`로 이미 열린 이전 PR이나 브랜치(`feature/<앱>-*`)가 있는지 본다. 있으면 새로 시작하지 않는다. 그 PR을 이 절의 기준으로 점검해 빠진 항목을 알려 주고, 담당자가 원하면 그 브랜치에서 이어서 작업한다.
1. **브랜치.** 최신 `main`에서 `feature/<앱>-monorepo`를 딴다.
2. **원본 받기.** 저장소 밖의 임시 디렉터리에 원본을 `git clone --depth 1`로 받는다. 원본의 파일 목록을 보여 주고 아래 분류를 사용자와 확인한다.
3. **가져오지 않을 것.**
   - `.git`, `.gitmodules`, proto 서브모듈 디렉터리(mobile의 `proto/`)
   - 빌드 산출물과 캐시: `build/`, `.dart_tool/`, `node_modules/`, `out/`, `dist/` 등
   - 시크릿: `.env`(`.env_example` 같은 예시 파일은 가져온다), `key.properties`, `*.jks`, `*.keystore`, 인증서, 원본 `.gitignore`가 제외하던 설정 파일(`google-services.json`, `GoogleService-Info.plist`, `firebase_options.dart` 등). 그 밖에 `private_key`, `secret`, `password`, `token` 같은 값이 든 파일은 `grep`으로 찾아 사용자에게 묻는다.
   - 같은 이름이라도 내용으로 판단한다. FlutterFire가 만든 `firebase.json`은 프로젝트 ID와 앱 ID만 있어 가져와도 되지만, `private_key`가 든 서비스 계정 키(api의 `firebase.json`)는 시크릿이다.
   - 원본 저장소의 `.github/`. GitHub는 루트 `.github/`만 읽고, CI는 아직 정하지 않았다. 무엇이 있었는지는 PR 본문에 남긴다.
   - 에디터·개인 설정(`.vscode/`, `.githooks/` 등)은 담당자에게 남길지 묻는다.
4. **복사.** 나머지를 `<앱>/`으로 복사하고 `.gitkeep`을 지운다.
5. **ignore와 attributes.** 앱의 `.gitignore`, `.gitattributes` 규칙을 루트 파일로 옮긴다. 경로가 앱 안에서만 맞도록 `<앱>/` 접두어를 붙이고, 앱 안의 파일은 지운다. 시크릿 파일 이름이 루트 `.gitignore`에 있는지 확인한다.
6. **proto.** 클라이언트는 루트 `proto/danmalgi`(공개 API)만 쓴다. `backend/proto`는 쓰지 않는다. 앱의 proto 생성 스크립트가 서브모듈 대신 루트 `proto/danmalgi`를 읽도록 고친다. 생성물을 커밋할지는 원본 저장소의 방식을 따르고, 그 결정을 앱 문서에 적는다.
7. **버전.** 저장소 버전은 하나다(`docs/git-flow.md`). `pubspec.yaml`이나 `package.json`의 버전을 저장소 버전에 맞출지 담당자와 정한다.
8. **문서와 지침.**
   - 앱 안의 문서는 `docs/frontend/<앱>/`으로 옮긴다. 앱 디렉터리에는 `docs/`를 두지 않는다. 앱 루트의 README는 실행 방법을 짧게 쓰고 `docs/frontend/<앱>/`을 가리키게 한다.
   - 원본의 에이전트 지침(CLAUDE.md, AGENTS.md 등)은 지우지 말고 `<앱>/AGENTS.md`로 모아 둔다. 내용 정리는 6절에서 한다.
9. **개발 도구 목록.** `python tool/devenv.py check --role <앱>`에 반영되지 않은 프로젝트가 나오면, setup의 "도구 목록 갱신" 단계대로 `tool/requirements.toml`을 고쳐 같은 브랜치에 넣는다. 원본의 CI 설정과 README에 적힌 도구도 빠지지 않았는지 본다.
10. **검증.** 담당자 앞에서 실제로 돌리고 결과를 보여 준다. 실패하면 원인을 고친다.
   - mobile: `flutter pub get`, `flutter analyze`, `flutter test`
   - desktop: `yarn install`, `yarn typecheck`, `yarn lint`, `yarn build`
   - 두 앱 공통: `git status --ignored`로 시크릿과 빌드 산출물이 추적되지 않는지 확인한다.
11. **저장소 문서 갱신.**
    - `AGENTS.md`의 "`mobile/`, `desktop/`은 아직 비어 있다" 줄
    - `README.md`의 구조와 시작하기
    - `CHANGELOG.md`의 Unreleased
12. **마무리.** 바뀐 내용을 요약한다. 사용자가 요청하면 커밋하고 `main`으로 PR을 연다. 루트 파일을 바꿨으므로 다른 담당자에게도 리뷰를 요청한다.

## 6. 문서 작성

앱을 처음 보는 사람과 에이전트가 문서만 읽고 실행하고 수정할 수 있게 만든다. 문서는 한국어로 쓰고 코드 식별자는 원문 그대로 둔다. 모든 내용은 코드와 설정 파일에서 확인한 사실로만 쓰고, 확인하지 못한 것은 담당자에게 묻는다. 시크릿은 파일과 키 이름까지만 쓴다.

먼저 아래 대상마다 지금 상태(없음, 부족함, 충분함)를 표로 보여 주고, 담당자와 이번에 쓸 범위를 정한다.

### 6-1. 앱 디렉터리

- **`<앱>/README.md`**: 이 디렉터리가 무엇인지, 실행·테스트 명령 몇 줄, 자세한 문서(`docs/frontend/<앱>/`) 링크. 길게 쓰지 않는다.
- **`<앱>/AGENTS.md`**: 이 앱에서 작업하는 에이전트를 위한 지침. 루트 `AGENTS.md`와 겹치는 내용은 쓰지 않는다.
  - 구조: 주요 디렉터리와 각 역할, 코드를 어디에 두는지
  - 명령: 실행, 빌드, 테스트, lint, 포맷, proto 생성
  - 규칙: 상태 관리·라우팅·네이밍처럼 코드에서 지키고 있는 관례, 손으로 고치면 안 되는 생성물
  - 원본 저장소의 에이전트 지침이 있으면 이 앱에 해당하는 것만 옮긴다.
- **`<앱>/CLAUDE.md`**: 루트와 같은 방식으로 `@AGENTS.md` 한 줄과 Claude Code 전용 내용만 둔다. Codex는 `AGENTS.md`를, Claude Code는 `CLAUDE.md`를 읽으므로 둘 다 같은 지침을 보게 된다.

### 6-2. `docs/frontend/<앱>/`

- **README.md**: 기존 내용은 두고 아래 절을 더한다.
  - 구조: 앱 디렉터리의 주요 폴더와 역할
  - 실행: 개발 실행, 빌드, 테스트 명령과 필요한 기기·에뮬레이터
  - proto: 생성 명령, 생성물 위치, 생성물을 커밋하는지
  - 설정: 필요한 로컬 설정 파일과 키 이름
- **wireframe/, design/**: 이미 있는 화면과 디자인 자료를 정리한다. 원본 저장소나 디자인 도구에 있는 자료의 위치를 담당자에게 묻는다.
- **별도 문서**: README 한 절로 담기 어려운 주제는 파일을 따로 만들고 README 표에 링크한다. 예:
  - `architecture.md`: 레이어 구성, 상태 관리, 라우팅, 서버 연결(gRPC 클라이언트, 인증 토큰, 재연결)
  - `build-release.md`: 플랫폼별 빌드, 서명, 스토어·배포, CD
  - `testing.md`: 테스트 종류와 실행 방법, 테스트를 두는 위치
- **공용 디자인**: 두 앱이 함께 쓰는 색, 글꼴, 컴포넌트는 `docs/frontend/design/`에 둔다. 다른 앱 담당자와 맞출 항목을 목록으로 정리해 준다.

### 6-3. 저장소 공통 문서

다른 영역 담당자도 읽는 문서라 바꾸면 그 담당자에게 리뷰를 요청한다.

- **루트 `README.md`**: 프로젝트 구조의 앱 설명, 기술 스택, 시작하기에 앱 실행 방법(서버 실행 표처럼 앱 README 링크), 문서 표
- **루트 `AGENTS.md`**: 구조 주석, "`mobile/`, `desktop/`은 아직 비어 있다" 줄, 하위 지침 파일 예시에 `<앱>/AGENTS.md`
- **`docs/frontend/README.md`**: 앱 문서 표에 새로 만든 문서
- **`docs/issue/`**: 문서를 쓰다 발견한 버그나 기술 부채는 `docs/issue/template/`으로 기록한다.
- **`docs/architect/`**: backend와 맞춰야 하는데 문서가 없는 동작을 찾으면 그 절차대로 제안 문서를 만든다.
- **`CHANGELOG.md`**: Unreleased에 기록한다.

### 6-4. 마무리

- 새로 쓴 명령은 실제로 실행해 문서대로 동작하는지 확인한다.
- 상대 링크가 실제 파일을 가리키는지 확인한다.
- 바뀐 내용을 요약한다. 커밋과 PR은 요청할 때만 한다.

## 7. 설계 참여

`docs/architect/README.md`의 절차(제안 → 확인 → 수락 → 완료)를 설명한다. 상태가 "제안"이면서 이 역할의 확인이 비어 있는(⬜) 문서를 찾아 목록으로 보여 준다. 사용자가 고른 문서를 함께 읽고, 앱 입장에서 확인할 점이나 수정 제안을 정리한다.
