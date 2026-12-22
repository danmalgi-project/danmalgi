package test

import (
	"context"
	"errors"
	"testing"

	"github.com/danmalgi-project/danmalgi-chat-server/internal/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockUploader struct {
	putErr     error
	presignURL string
	presignErr error
}

func (m *mockUploader) PutObject(_ context.Context, key string, _ []byte, _ string) error {
	return m.putErr
}

func (m *mockUploader) PresignObjectURL(_ context.Context, key string) (string, error) {
	if m.presignErr != nil {
		return "", m.presignErr
	}
	return m.presignURL + "/" + key + "?X-Amz-Expires=3600&X-Amz-Signature=abc", nil
}

// Upload은 업로드만 수행하고 저장용 key(path)를 반환한다. presign은 하지 않는다.
func TestFileRepository_Upload_ReturnsKey(t *testing.T) {
	uploader := &mockUploader{}
	repo := repository.NewFileRepository(uploader)

	key, err := repo.Upload(context.Background(), []byte("fake image bytes"), "image/jpeg", "abc123.jpg")

	require.NoError(t, err)
	assert.Equal(t, "abc123.jpg", key)
}

func TestFileRepository_Upload_PutObjectFailure(t *testing.T) {
	uploader := &mockUploader{putErr: errors.New("r2 connection error")}
	repo := repository.NewFileRepository(uploader)

	_, err := repo.Upload(context.Background(), []byte("fake image bytes"), "image/jpeg", "abc123.jpg")

	assert.Error(t, err)
}

// GetPresignedURL은 저장된 key로 조회 시점에 presigned URL을 발급한다.
func TestFileRepository_GetPresignedURL_Success(t *testing.T) {
	uploader := &mockUploader{presignURL: "https://account.r2.cloudflarestorage.com/bucket"}
	repo := repository.NewFileRepository(uploader)

	url, err := repo.GetPresignedURL(context.Background(), "abc123.jpg")

	require.NoError(t, err)
	assert.Contains(t, url, "abc123.jpg")
	assert.Contains(t, url, "X-Amz-Signature")
}

func TestFileRepository_GetPresignedURL_Failure(t *testing.T) {
	uploader := &mockUploader{presignErr: errors.New("presign error")}
	repo := repository.NewFileRepository(uploader)

	_, err := repo.GetPresignedURL(context.Background(), "abc123.jpg")

	assert.Error(t, err)
}
