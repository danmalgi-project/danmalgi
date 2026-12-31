# 이미지 저장소 (Cloudflare R2)

프로필 이미지와 채널 이미지가 어떻게 들어가고 어떻게 나오는지 정리한다.
두 이미지는 URL을 발급하는 방식이 다르고, 이 문서의 절반이 그 차이다.

## 업로드 경로

```mermaid
flowchart LR
    R["UploadProfile / UploadChannelImage<br/>UpdateDirectMessageChannel<br/>bytes image + extension"]
      --> V["validator<br/>5MB · 확장자 허용 목록"]
      --> P["ImageProcessor.toWebp<br/>디코딩 · 긴 변 512px 축소 · webp"]
      --> U["R2Uploader<br/>key = {prefix}/{id}/{UUID}.webp"]
      --> D["DB에는 key만 저장"]
      --> O["응답에서 URL로 조립"]
```

- 입력 확장자와 무관하게 항상 webp로 바꿔 저장한다. 긴 변이 512px를 넘을 때만 비율을 유지해 줄인다.
- 디코딩·인코딩 실패는 `InvalidImageException`(`INVALID_ARGUMENT`)이다. 확장자는 신뢰하지 않는다. validator의 확장자 검사는 조기 거부용이고 실제 판별은 디코딩이 한다.
- `scrimage-webp`는 네이티브 `cwebp` 바이너리를 쓴다. Docker 베이스 이미지를 슬림 이미지로 바꾸면 여기서 깨질 수 있다.
- DB 컬럼(`profile_image_url`, `channel_image_url`)에는 URL이 아니라 object key가 들어간다.

## 키 규칙

| 대상 | key |
| --- | --- |
| 프로필 | `profiles/{userId}/{UUID}.webp` |
| 채널 | `channels/{channelId}/{UUID}.webp` |

- 업로드마다 UUID가 새로 붙어 같은 경로를 덮어쓰지 않는다. 그래서 오브젝트가 immutable이고 `Cache-Control: immutable`을 붙인다.

> ⚠ 이전 오브젝트를 지우지 않는다. 업로드할수록 R2에 쌓이고, 채널이 삭제돼도 그 채널 이미지는 남는다. `R2Uploader`에 삭제 메서드가 없고 정리 배치도 없다.

## URL 발급

| | 프로필 | 채널 |
| --- | --- | --- |
| 메서드 | `R2Uploader.toPublicUrl` | `R2Uploader.generatePresignedUrl` |
| 결과 | `{r2.public-base-url}/{key}` | 서명된 GET URL |
| 만료 | 없음 | 1시간 |
| 캐시 | Redis `user:{id}`에 담긴다 | 담으면 안 된다 |
| 조립 시점 | 캐시에 넣기 전 | 응답을 만들 때마다 |

프로필 이미지는 chat과 signaling이 Redis `user:{id}`를 직접 읽어서 쓴다. 서명 URL을 캐시에 넣으면 TTL보다 먼저 만료되거나 만료 시각이 다른 값이 남는다. 그래서 프로필만 R2를 public으로 열고 만료 없는 URL을 쓴다.
채널 이미지는 그런 공유가 없어 presign으로 둔다. 채널 이미지 URL을 캐시하거나 클라이언트가 오래 들고 있으면 만료 뒤 깨진다.

프로필 URL을 캐시에 넣기 전에 조립하는 이유는 [`../architect/overview.md`](../architect/overview.md)에 있다.

`toPublicUrl`이 실제로 열리려면 R2의 `profiles/`를 public으로 노출하고 custom domain을 연결해 두어야 한다.

> ⚠ 프로필 이미지에는 접근 제어가 없다. public URL은 키를 아는 누구나 연다.

### 레거시 절대 URL

`http`로 시작하는 값은 예전에 절대 URL을 컬럼에 넣던 데이터다. 두 메서드가 이 값을 다르게 다룬다.

| | 동작 |
| --- | --- |
| `toPublicUrl` | 원본을 그대로 돌려준다 |
| `generatePresignedUrl` | 빈 문자열 `""`을 돌려준다 |

> ⚠ 의도한 차이인지 불분명하다. 채널 이미지에 레거시 값이 있으면 이미지가 사라진다.

## 입력 검증

`UserGrpcValidator`(프로필)와 `DirectMessageGrpcValidator`(채널)가 같은 규칙을 쓴다. 최대 5MB이고 확장자는 `jpg`, `jpeg`, `png`, `gif`, `webp`다.
이미지는 presigned PUT이 아니라 gRPC 메시지의 `bytes` 필드로 본문에 실어 보낸다.

> ⚠ gRPC 기본 수신 한도(4MB)와 5MB 검증이 어긋난다. 수신 한도를 바꾸는 설정이 없어 4MB~5MB 이미지는 validator에 닿기 전에 `RESOURCE_EXHAUSTED`로 끊긴다. 대용량을 받으려면 presigned PUT이 맞다.

## 함께 볼 문서

- [overview.md](overview.md) — 이미지 컬럼값과 응답 URL, 지워지지 않는 것
- [dm-channel.md](dm-channel.md) — 채널 이미지를 다시 받는 경로(단건 조회)
- [`backend/api/README.md`](../../../backend/api/README.md) — R2 설정 키
