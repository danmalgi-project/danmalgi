# MVP

친구를 추가하고, 1:1·그룹으로 메시지를 주고받고, 음성·영상으로 통화하는 첫 버전.

| 항목 | 내용 |
| --- | --- |
| 목표 버전 | `1.0.0` |
| 상태 | 진행 |
| 목표 일정 | 미정 |

상태 값과 작성 규칙은 [README.md](README.md)에 있다. 상태는 아래 진행 표에만 적는다.

## 진행 표

| 기능 | backend | mobile | desktop | design |
| --- | --- | --- | --- | --- |
| [계정](#계정) | 완료 | 진행 | 대기 | 대기 |
| [친구](#친구) | 완료 | 진행 | 대기 | 대기 |
| [DM 채널](#dm-채널) | 완료 | 진행 | 대기 | 대기 |
| [채팅](#채팅) | 진행 | 진행 | 대기 | 대기 |
| [푸시 알림](#푸시-알림) | 진행 | 진행 | 대기 | 대기 |
| [통화](#통화) | 진행 | 진행 | 대기 | 대기 |

desktop은 앱(`danmalgi_win`)을 `desktop/`으로 이전하기 전이다. 이전이 끝나면 기능별 작업을 적는다.

## 기능

### 계정

회원가입하고 로그인해 내 프로필을 갖추고, 다른 유저를 찾는다.

| 항목 | 내용 |
| --- | --- |
| 공개 API | `auth.v1`, `user.v1` |

#### 범위

이 버전에 들어가는 것:

- 회원가입, 로그인
- 프로필 사진 올리기
- 이름·태그 확인과 태그 변경
- 유저 검색

이 버전에 들어가지 않는 것:

- 없음

#### backend

- [x] `auth.v1`, `user.v1` 구현 (api)
- [x] 긴 name으로 `Register`하면 pending 세션이 소모되던 문제 수정. 길이 검사를 저장 전으로 옮기고 `VerifyNameAndTag`도 같은 규칙으로 거절 — [이슈 #13](https://github.com/danmalgi-project/danmalgi/issues/13)

#### mobile

`features/auth`, `features/user`, `features/onboarding`에 구현돼 있다.

- [ ] 가입 닉네임 입력란을 16자로 제한하고, `INVALID_ARGUMENT`면 원인을 보여 주기 — [이슈 #13](https://github.com/danmalgi-project/danmalgi/issues/13)
- 남은 작업은 mobile 담당이 적는다.

#### desktop

- 앱 이전 뒤에 적는다.

#### design

- design 담당이 적는다.

### 친구

친구 요청을 주고받아 친구를 맺고, 친구 목록을 본다.

| 항목 | 내용 |
| --- | --- |
| 공개 API | `relationship.v1`, `friend.v1` |

#### 범위

이 버전에 들어가는 것:

- 친구 요청 보내기, 받은·보낸 요청 목록
- 요청 수락·거절·취소
- 친구 목록, 친구 상태 변경

이 버전에 들어가지 않는 것:

- 없음

#### backend

- [x] `relationship.v1`, `friend.v1` 구현 (api)

#### mobile

`features/friend`에 구현돼 있다.

- 남은 작업은 mobile 담당이 적는다.

#### desktop

- 앱 이전 뒤에 적는다.

#### design

- design 담당이 적는다.

### DM 채널

친구와 1:1 또는 그룹 채널을 만들고 관리한다.

| 항목 | 내용 |
| --- | --- |
| 공개 API | `dm.v1` |

#### 범위

이 버전에 들어가는 것:

- 1:1·그룹 채널 만들기, 채널 목록과 상세
- 채널 이름·이미지 변경
- 채널 나가기

이 버전에 들어가지 않는 것:

- 없음

#### backend

- [x] `dm.v1` 구현 (api)

#### mobile

`features/directmessage`에 구현돼 있다.

- 남은 작업은 mobile 담당이 적는다.

#### desktop

- 앱 이전 뒤에 적는다.

#### design

- design 담당이 적는다.

### 채팅

채널에서 메시지를 주고받고, 읽음 상태를 맞춘다.

| 항목 | 내용 |
| --- | --- |
| 공개 API | `chat.v1` |
| 설계 문서 | [chat-message-delivery.md](../architect/chat-message-delivery.md) |

#### 범위

이 버전에 들어가는 것:

- 메시지 보내기, 앱 전체 상시 수신 스트림
- 메시지 수정·삭제
- 이전 메시지 조회
- 읽음 표시와 안 읽은 수

이 버전에 들어가지 않는 것:

- 없음

#### backend

- [x] `chat.v1` 구현 (chat). 수신 경로는 설계 문서대로 구현됨
- [ ] [chat-message-delivery.md](../architect/chat-message-delivery.md) 수락 (mobile·desktop 확인 대기)

#### mobile

`features/chat`에 구현돼 있다.

- [ ] [chat-message-delivery.md](../architect/chat-message-delivery.md) 확인
- [ ] `ReceiveMessage`를 채팅방마다 열던 방식에서 앱 전체 상시 스트림 하나로 전환 — [이슈 #12](https://github.com/danmalgi-project/danmalgi/issues/12)

#### desktop

- [ ] [chat-message-delivery.md](../architect/chat-message-delivery.md) 확인
- 구현 작업은 앱 이전 뒤에 적는다.

#### design

- design 담당이 적는다.

### 푸시 알림

앱이 메시지를 받을 수 없을 때 새 메시지를 알림으로 알린다.

| 항목 | 내용 |
| --- | --- |
| 공개 API | `auth.v1` (`UpsertFcmToken`) |
| 설계 문서 | [chat-message-delivery.md](../architect/chat-message-delivery.md) |

#### 범위

이 버전에 들어가는 것:

- 기기 FCM 토큰 등록
- 수신 스트림이 없는 기기에 새 메시지 FCM 발송

이 버전에 들어가지 않는 것:

- 없음

#### backend

- [x] `UpsertFcmToken` 구현 (api)
- [x] FCM 발송 구현 (chat)
- [ ] 발송 조건을 정한 [chat-message-delivery.md](../architect/chat-message-delivery.md) 수락

#### mobile

- [ ] 채팅의 스트림 전환에 맞춰 FCM 처리 규칙 맞추기 ([채팅](#채팅)의 mobile 작업과 함께)

#### desktop

- [ ] 데스크톱 알림 방식 정하기 (FCM 사용 여부)

#### design

- design 담당이 적는다.

### 통화

채널에서 WebRTC로 음성·영상 통화를 한다.

| 항목 | 내용 |
| --- | --- |
| 공개 API | `signaling.v1` |

#### 범위

이 버전에 들어가는 것:

- 채널 음성·영상 통화 (SFU)
- 통화 시작 시각 조회

이 버전에 들어가지 않는 것:

- 없음

#### backend

- [x] `signaling.v1` 구현 (signaling)
- [x] 존재하지 않는 userId로 패닉하는 문제 수정 — [PR #9](https://github.com/danmalgi-project/danmalgi/pull/9)

#### mobile

`features/voice`에 구현돼 있다.

- 남은 작업은 mobile 담당이 적는다.

#### desktop

- 앱 이전 뒤에 적는다.

#### design

- design 담당이 적는다.
