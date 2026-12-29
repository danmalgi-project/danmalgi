---
name: setup
description: danmalgi 개발 환경을 구성한다. 사용자의 역할(backend, mobile, desktop)에 필요한 프로그램과 시스템 라이브러리를 점검하고, 승인을 받아 설치한 뒤 동작을 확인한다. 새 PC 준비, 도구 버전 갱신, "환경 설정", "개발 환경 구성", "필요한 거 설치" 요청에 쓴다.
---

# setup

이 저장소에서 개발하는 데 필요한 도구를 갖춘다. 무엇이 필요한지와 어떻게 설치하는지는 `tool/devenv.py`와 `tool/requirements.toml`이 정한다. 이 문서는 그 도구를 언제, 어떤 순서로 쓰는지만 정한다. 필요한 도구가 바뀌면 이 문서가 아니라 `tool/requirements.toml`을 고친다.

몇 번을 다시 실행해도 된다. 이미 갖춘 도구는 건너뛴다.

## 규칙

- 설치 명령은 계획을 사용자에게 보여 주고 승인을 받은 뒤에만 실행한다.
- 관리자 권한(UAC, `sudo` 암호)이나 브라우저 로그인이 필요한 명령은 사용자가 직접 실행하게 한다. Claude Code에서는 `! <명령>`으로 입력하도록 안내한다.
- 셸 프로필(`.bashrc`, `.zshrc`, 시스템 PATH)은 사용자가 승인한 경우에만 고친다.
- 시크릿 값은 만들거나 적지 않는다. 필요한 파일과 키 이름만 알려 준다.

## 순서

1. **Python 확인.** `python --version`(없으면 `python3 --version`)이 3.11 이상인지 본다. 없거나 낮으면 승인을 받고 설치한다.
   - Windows: `winget install --id Python.Python.3.13 -e`
   - macOS: `brew install python@3.13`
   - Linux: `sudo apt-get install -y python3`

   이후 명령의 `python`은 이 단계에서 찾은 실행 파일로 바꿔 쓴다.

2. **역할 확인.** 사용자가 역할을 말했으면 그것을 쓴다. 아니면 `python tool/devenv.py whoami`로 README.md 담당 표에서 찾고, 사용자에게 맞는지 묻는다. 찾지 못하면 역할을 묻는다. 여러 역할이면 쉼표로 잇는다(`backend,mobile`).

3. **점검.** `python tool/devenv.py check --role <역할>`. 모두 `OK`면 6단계로 간다.

4. **설치 계획.** `python tool/devenv.py install --role <역할>`은 실행하지 않고 계획만 출력한다. 출력을 그대로 보여 주고, 수동 설치 항목은 따로 짚어 준다. 승인을 받는다.

5. **설치.** `python tool/devenv.py install --role <역할> --yes`. 실패한 항목은 출력된 원인과 수동 안내를 전한다. 마지막의 "설치 뒤 할 일"은 하나씩 처리한다.
   - `gh auth login`처럼 대화형 명령은 사용자가 실행한다.
   - PATH 추가가 필요하면 OS에 맞는 방법을 보여 주고, 승인을 받으면 반영한다. 반영 뒤에는 새 터미널에서 다시 점검해야 한다고 알린다.

6. **역할별 확인.** 해당 역할만 실행한다.
   - backend
     - `bash backend/scripts/gen-proto.sh --check`
     - `backend/chat`, `backend/signaling`에서 `go build ./...`
     - `backend/api`에서 `./gradlew compileJava` (Windows는 `gradlew.bat`)
     - 로컬 실행에 필요한 설정 파일은 `docs/backend/<서버>/`의 README에서 키 이름을 찾아 알려 준다.
   - mobile: `flutter doctor`. `mobile/pubspec.yaml`이 있으면 `mobile/`에서 `flutter pub get`.
   - desktop: `desktop/package.json`이 있으면 `desktop/`에서 `yarn install`.

7. **보고.** `python tool/devenv.py check --role <역할>`을 다시 실행해 결과 표를 보여 준다. 남은 항목과 사용자가 해야 할 일을 정리한다.
