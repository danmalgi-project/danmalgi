@AGENTS.md

# Claude Code 전용

## 모델 사용

- 설계·복잡한 판단(아키텍처 설계, 여러 요소를 따져야 하는 문제)은 opus 모델로 한다.
- 구현 위주의 가벼운 작업(단순 구현, 작은 수정, 반복 작업)은 sonnet 모델로 한다.

## Windows에서 cgo 의존 명령

- `go test -race` 등 cgo가 필요한 명령은 PowerShell 툴로 실행한다. Bash 툴 sandbox가 `cgo.exe` 자식 프로세스를 막아 `runtime/cgo: ...cgo.exe: exit status 2`로 실패한다. 코드 결함이 아니므로 코드를 의심하지 말고 PowerShell 툴로 다시 실행한다.
