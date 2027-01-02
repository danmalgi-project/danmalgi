# Changelog

이 저장소의 변경 기록. 버전은 [유의적 버전(SemVer)](https://semver.org/lang/ko/)을 따르고, 저장소 전체에 하나만 둔다.
작성 규칙은 [`docs/git-flow.md`](docs/git-flow.md#변경-기록)에 있다.

## Unreleased

### 추가

- 모노레포 구성: `backend/{api,chat,signaling}`, `mobile/`, `desktop/`, `docs/`
- 루트 README에 소개, 기능, 아키텍처, 기술 스택, 시작하기, 협업 규칙 추가
- 모바일 앱을 `danmalgi-mobile` 저장소에서 커밋 이력과 함께 `mobile/`로 이전
- 버전별 목표 기능과 진행 상황을 `docs/roadmap/`에서 관리. 버전마다 문서 하나(진행 표 + 기능별 범위·작업)를 두고, 첫 문서는 `mvp.md`(목표 `1.0.0`)

### 변경

- 버전을 `1.0.0`부터 시작한다. api `build.gradle`의 `version`도 `1.0.0`으로 맞춤
- proto 단일 소스화: 공개 API는 `proto/danmalgi`, 서버 내부 API는 `backend/proto/danmalgi`
- Go 서버 proto 생성 스크립트를 `backend/scripts/gen-proto.sh`로 통합
- 서버 문서를 `docs/backend/<서버>/`로 이동
- 서버 간 계약 문서를 `docs/backend/architect/`로, 클라이언트 스트림 계약을 `docs/architect/`로 이동 (api ↔ chat 계약은 한 문서로 통합)
- 설계 문서를 제안 → 확인 → 수락 → 완료 절차로 진행 (`docs/architect/` 세 쪽, `docs/backend/architect/` 세 모듈). 템플릿 추가
- `docs/frontend/architect/` 제거, 두 앱 공통 디자인 자리로 `docs/frontend/design/` 추가
- 개발 환경 도구 `tool/devenv.py`: README 담당 표로 역할을 찾아 필요한 도구를 점검하고 winget·brew·apt로 설치
- Codex·Claude Code 공용 skill `setup`(개발 환경 구성), `onboard`(새 팀원 안내: 환경 구성 → mobile·desktop 앱 이전 → 문서 작성)
- backend 서비스 지침을 `AGENTS.md`로 옮기고 `CLAUDE.md`는 `@AGENTS.md`로 가리키게 함 (Codex도 서비스 지침을 읽도록)
- `docs/backend` 재구성: 서버마다 `README.md` + `overview.md` + 기능별 문서로 평평하게 정리하고, 백엔드 전체 개요(`architect/overview.md`)를 추가. 코드를 옮겨 적은 내용과 중복을 덜어내고 코드와 어긋난 서술을 바로잡음. 코드 규약은 각 서버 `AGENTS.md`로 옮김
- 이슈 관리를 `docs/issue/`에서 GitHub Issues로 옮김. 남아 있던 이슈 문서 8개는 #12~#19로 올리고 `docs/issue/`를 지움

### 수정

- Docker 이미지에 로컬 시크릿(`.env`, `firebase.json`, `application-local.yaml` 등)이 들어가지 않도록 제외
- signaling Dockerfile이 단일 파일만 빌드하던 문제
- chat CI workflow에 남아 있던 submodule checkout 설정 제거
- signaling README의 옛 이름 `danmalgi_webrtc_server`를 `danmalgi-signaling-server`로 정리
- signaling·chat: api가 유저를 빈 목록으로 돌려주면 인증 단계에서 패닉으로 프로세스가 죽을 수 있던 문제. recovery 인터셉터를 체인 맨 앞으로 옮겨 패닉을 서버 로그에 남기고 클라이언트에는 스택 없이 `Internal`로 응답
- api: 17자 이상 name으로 `Register`하면 pending 세션이 소모돼 같은 토큰으로 다시 가입할 수 없던 문제. name·tag 길이를 저장 전에 검사하고, pending 세션 삭제와 완료 마커 기록을 트랜잭션 커밋 뒤로 옮김. `VerifyNameAndTag`도 같은 길이 규칙으로 거절 ([#13](https://github.com/danmalgi-project/danmalgi/issues/13))
- signaling·chat: 토큰의 유저가 없으면 `NotFound`(api가 빈 목록을 주면 패닉)로 응답하던 것을 `Unauthenticated`로 거부. Redis 장애처럼 status가 없는 조회 실패는 `Unknown` 대신 `Internal`
