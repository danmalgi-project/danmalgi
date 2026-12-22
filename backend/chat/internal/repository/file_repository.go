package repository

import (
	"context"

	"github.com/danmalgi-project/danmalgi-chat-server/internal/domain"
	"github.com/pkg/errors"
)

type FileRepository interface {
	// Upload은 파일을 업로드하고 DB에 저장할 key(path)를 반환한다.
	Upload(ctx context.Context, file []byte, contentType string, filename string) (key string, err error)
	// GetPresignedURL은 저장된 key로 조회 시점에 presigned URL을 발급한다.
	GetPresignedURL(ctx context.Context, key string) (url string, err error)
}

type Uploader interface {
	PutObject(ctx context.Context, key string, body []byte, contentType string) error
	PresignObjectURL(ctx context.Context, key string) (string, error)
}

type FileRepositoryImpl struct {
	uploader Uploader
}

func NewFileRepository(uploader Uploader) *FileRepositoryImpl {
	return &FileRepositoryImpl{uploader: uploader}
}

func (f *FileRepositoryImpl) Upload(ctx context.Context, file []byte, contentType string, filename string) (string, error) {
	if err := f.uploader.PutObject(ctx, filename, file, contentType); err != nil {
		return "", domain.NewError(errors.WithStack(err), domain.INTERNAL, "failed to upload file")
	}
	return filename, nil
}

func (f *FileRepositoryImpl) GetPresignedURL(ctx context.Context, key string) (string, error) {
	url, err := f.uploader.PresignObjectURL(ctx, key)
	if err != nil {
		return "", domain.NewError(errors.WithStack(err), domain.INTERNAL, "failed to generate presigned url")
	}
	return url, nil
}
