#!/usr/bin/env bash
#
# proto -> Go 코드 생성. Go 서비스마다 <서비스>/pkg/gen 아래에 생성물을 만들고, 생성물은 커밋한다.
#
#   proto/danmalgi           공개 API (클라이언트와 공유)
#   backend/proto/danmalgi   서버 간 내부 API
#
# 사용법 (어디서 실행해도 된다. 서비스는 backend/ 아래 디렉터리 이름):
#   backend/scripts/gen-proto.sh                         Go 서비스 전체 생성
#   backend/scripts/gen-proto.sh danmalgi_chat           지정한 서비스만 생성
#   backend/scripts/gen-proto.sh --check [서비스...]      생성물이 proto 와 어긋났는지만 확인 (pkg/gen 은 건드리지 않음)
#
# 종료 코드: 0 정상 / 1 --check 에서 생성물이 낡음 / 2 환경 문제
#
# 설계:
#   - 공개·내부를 나눠 두 번 돌린다. 공개는 -I proto/danmalgi, 내부는 -I backend/proto/danmalgi -I proto/danmalgi.
#     canonical name 이 user/v1/user.proto, chat_store/v1/chat_store.proto 처럼 되어
#     pkg/gen/public/<도메인>/v1, pkg/gen/private/<도메인>/v1 아래로 떨어진다.
#   - go_package 는 proto 파일에 고정하지 않고 M 플래그로 서비스마다 지정한다.
#     같은 proto 를 여러 Go 모듈이 각자 자기 import path 로 생성하기 때문이다.
#   - Java(api)는 Gradle protobuf 플러그인이 같은 두 디렉터리를 직접 읽는다 (backend/danmalgi_api/build.gradle).
set -euo pipefail

# 경로는 모두 저장소 루트 기준이다.
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT"

PUBLIC_DIR=proto/danmalgi
PRIVATE_DIR=backend/proto/danmalgi
GO_SERVICES=(backend/danmalgi_chat backend/danmalgi_signaling)

# 생성하지 않는 proto. 예전 proto-build 용이라 go_package 가 다른 모듈을 가리킨다.
EXCLUDE=(etc/room.proto)

DO_CHECK=0
SERVICES=()
while [[ $# -gt 0 ]]; do
  case "$1" in
    --check)   DO_CHECK=1; shift ;;
    -h|--help) sed -n '2,22p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'; exit 0 ;;
    -*)        echo "error: 알 수 없는 옵션 '$1'" >&2; exit 2 ;;
    *)         svc="${1%/}"; SERVICES+=("backend/${svc#backend/}"); shift ;;
  esac
done
[[ ${#SERVICES[@]} -eq 0 ]] && SERVICES=("${GO_SERVICES[@]}")

for cmd in protoc protoc-gen-go protoc-gen-go-grpc; do
  if ! command -v "$cmd" >/dev/null 2>&1; then
    echo "error: $cmd 가 없습니다." >&2
    echo "  protoc:             https://github.com/protocolbuffers/protobuf/releases" >&2
    echo "  protoc-gen-go:      go install google.golang.org/protobuf/cmd/protoc-gen-go@latest" >&2
    echo "  protoc-gen-go-grpc: go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest" >&2
    exit 2
  fi
done

excluded() {
  local canon="$1" pat
  for pat in "${EXCLUDE[@]}"; do [[ "$canon" == "$pat" ]] && return 0; done
  return 1
}

# canonical name 목록 (예: user/v1/user.proto)
collect() {
  local dir="$1" file canon
  while IFS= read -r file; do
    canon="${file#"$dir"/}"
    excluded "$canon" || echo "$canon"
  done < <(find "$dir" -name '*.proto' | sort)
}

mapfile -t PUBLIC_CANON < <(collect "$PUBLIC_DIR")
mapfile -t PRIVATE_CANON < <(collect "$PRIVATE_DIR")

# generate <서비스> <출력 루트>
generate() {
  local svc="$1" out="$2" module canon dir m_args=() go_opts=() grpc_opts=() m

  module="$(awk '$1 == "module" { print $2; exit }' "$svc/go.mod")"
  [[ -n "$module" ]] || { echo "error: $svc/go.mod 에서 module 을 찾지 못했습니다." >&2; exit 2; }

  # user/v1/user.proto -> <module>/pkg/gen/public/user/v1;userv1
  for canon in "${PUBLIC_CANON[@]}"; do
    dir="$(dirname "$canon")"
    m_args+=("M${canon}=${module}/pkg/gen/public/${dir};$(tr -d '/' <<<"$dir")")
  done
  for canon in "${PRIVATE_CANON[@]}"; do
    dir="$(dirname "$canon")"
    m_args+=("M${canon}=${module}/pkg/gen/private/${dir};$(tr -d '/' <<<"$dir")")
  done

  go_opts=(--go_opt=paths=source_relative)
  grpc_opts=(--go-grpc_opt=paths=source_relative)
  for m in "${m_args[@]}"; do
    go_opts+=("--go_opt=$m")
    grpc_opts+=("--go-grpc_opt=$m")
  done

  mkdir -p "$out/public" "$out/private"

  protoc -I "$PUBLIC_DIR" \
    --go_out="$out/public" "${go_opts[@]}" \
    --go-grpc_out="$out/public" "${grpc_opts[@]}" \
    "${PUBLIC_CANON[@]/#/$PUBLIC_DIR/}"

  protoc -I "$PRIVATE_DIR" -I "$PUBLIC_DIR" \
    --go_out="$out/private" "${go_opts[@]}" \
    --go-grpc_out="$out/private" "${grpc_opts[@]}" \
    "${PRIVATE_CANON[@]/#/$PRIVATE_DIR/}"
}

status=0
for svc in "${SERVICES[@]}"; do
  [[ -f "$svc/go.mod" ]] || { echo "error: $svc 는 Go 서비스가 아닙니다 (go.mod 없음)." >&2; exit 2; }
  gen="$svc/pkg/gen"

  if [[ $DO_CHECK -eq 1 ]]; then
    tmp="$(mktemp -d)"
    generate "$svc" "$tmp"
    # core.autocrlf=true 체크아웃은 CRLF 라 --strip-trailing-cr 없이는 전부 diff 로 잡힌다.
    if diff -ru --strip-trailing-cr "$gen" "$tmp" >/dev/null 2>&1; then
      echo "ok    $gen"
    else
      echo "stale $gen" >&2
      # head 가 먼저 닫으면 diff 가 SIGPIPE 로 끝나므로 파이프 실패를 무시한다.
      diff -ru --strip-trailing-cr "$gen" "$tmp" | head -40 >&2 || true
      status=1
    fi
    rm -rf "$tmp"
  else
    # 지운 proto 의 생성물이 남지 않도록 비우고 다시 만든다.
    rm -rf "${gen:?}/public" "${gen:?}/private"
    generate "$svc" "$gen"
    echo "생성  $gen ($(find "$gen" -name '*.pb.go' | wc -l | tr -d ' ')개)"
  fi
done

if [[ $status -ne 0 ]]; then
  echo "" >&2
  echo "backend/scripts/gen-proto.sh 를 돌린 뒤 pkg/gen 변경을 함께 커밋하세요." >&2
  echo "(protoc / protoc-gen-go 버전이 다르면 헤더 주석만으로도 차이가 납니다)" >&2
fi
exit $status
