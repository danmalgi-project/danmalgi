package server

import (
	"net/http"
	"sync/atomic"
)

// HealthHandler는 서버가 종료 중이 아니면 200, 종료를 시작했으면 503을 돌려준다.
// 로드밸런서가 종료 중인 인스턴스로 새 연결(스트림 재접속 포함)을 보내지 않게 하기 위해서다.
func HealthHandler(shuttingDown *atomic.Bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if shuttingDown.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			w.Write([]byte("shutting down"))
			return
		}

		w.Write([]byte("success"))
	}
}
