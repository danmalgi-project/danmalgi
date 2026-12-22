package test

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/danmalgi-project/danmalgi-chat-server/internal/server"
	"github.com/stretchr/testify/assert"
)

func TestHealthHandler_Running_ReturnsOK(t *testing.T) {
	var shuttingDown atomic.Bool
	rec := httptest.NewRecorder()

	server.HealthHandler(&shuttingDown)(rec, httptest.NewRequest(http.MethodGet, "/health", nil))

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "success", rec.Body.String())
}

// 종료를 시작하면 로드밸런서가 새 연결을 보내지 않도록 503을 돌려준다.
func TestHealthHandler_ShuttingDown_ReturnsServiceUnavailable(t *testing.T) {
	var shuttingDown atomic.Bool
	shuttingDown.Store(true)
	rec := httptest.NewRecorder()

	server.HealthHandler(&shuttingDown)(rec, httptest.NewRequest(http.MethodGet, "/health", nil))

	assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
}
