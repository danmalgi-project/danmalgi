# 통화

채널에서 WebRTC로 음성·영상 통화를 한다.

| 항목 | 내용 |
| --- | --- |
| 버전 | [MVP](README.md) |
| 공개 API | `signaling.v1` |

상태는 [버전 README](README.md)의 진행 표에 있다. 이 문서에는 범위와 작업만 적는다.

## 범위

이 버전에 들어가는 것:

- 채널 음성·영상 통화 (SFU)
- 통화 시작 시각 조회

이 버전에 들어가지 않는 것:

- 없음

## backend

- [x] `signaling.v1` 구현 (signaling)
- [ ] 존재하지 않는 userId로 패닉하는 문제 수정 — [이슈](../../issue/2026-07-19-signaling-unknown-user-panic.md)

## mobile

`features/voice`에 구현돼 있다.

- 남은 작업은 mobile 담당이 적는다.

## desktop

- 앱 이전 뒤에 적는다.

## design

- design 담당이 적는다.
