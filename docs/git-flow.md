# git-flow

브랜치 운영 기본 규칙. 기본값으로 따르되 강제하지는 않는다.

## 브랜치

| 브랜치 | 용도 | 따는 곳 | PR 대상 |
| --- | --- | --- | --- |
| `main` | 기본 브랜치. 항상 병합된 최신 상태 | — | — |
| `feature/<이름>` | 기능 추가 | `main` | `main` |
| `fix/<이름>` | 버그 수정 | `main` (릴리즈 중이면 `release/<버전>`) | `main` (릴리즈 중이면 `release/<버전>`) |
| `release/<버전>` | 릴리즈 준비 | `main` | `main` |

예: `feature/chat-room-list`, `fix/signaling-reconnect`, `release/1.0.0`

## 흐름

### 평소

1. `main`에서 `feature/<이름>` 또는 `fix/<이름>` 브랜치를 딴다.
2. 작업 후 `main`으로 PR을 올리고 병합한다.

```
main ──●────────●────────●──
        \      /  \     /
 feature ●──●─●    fix ●
```

### 릴리즈

1. 릴리즈 시점에 `main`에서 `release/<버전>`을 딴다.
2. 릴리즈 기간에 그 릴리즈에 들어갈 수정은 `release/<버전>`으로 PR을 올린다.
3. 릴리즈가 끝나면 `release/<버전>`을 `main`으로 PR 올려 병합한다.

```
main    ──●──────────────────●──
           \                /
 release    ●──●─────●─────●
                \   /
             fix ●─●
```

릴리즈와 관계없는 작업은 릴리즈 기간에도 평소처럼 `main`으로 PR 한다.
