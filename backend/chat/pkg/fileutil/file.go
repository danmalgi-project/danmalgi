package fileutil

import (
	"fmt"
	"mime"
	"strings"

	"github.com/danmalgi-project/danmalgi-chat-server/internal/domain"
	"github.com/google/uuid"
	"github.com/pkg/errors"
)

const (
	MaxImageSize   = 10 * 1024 * 1024  // 10MB
	MaxVideoSize   = 100 * 1024 * 1024 // 100MB
	MaxDefaultSize = 50 * 1024 * 1024  // 50MB
)

func GetMaxFileSize(contentType string) int64 {
	switch {
	case strings.HasPrefix(contentType, "image/"):
		return MaxImageSize
	case strings.HasPrefix(contentType, "video/"):
		return MaxVideoSize
	default:
		return MaxDefaultSize
	}
}

func ValidateFile(file []byte, contentType string) error {
	maxSize := GetMaxFileSize(contentType)
	if int64(len(file)) > maxSize {
		return domain.NewError(
			errors.New("file too large"),
			domain.INVALID_INPUT,
			fmt.Sprintf("file size exceeds limit for %s", contentType),
		)
	}
	return nil
}

var extOverrides = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/gif":  ".gif",
	"image/webp": ".webp",
	"video/mp4":  ".mp4",
	"video/webm": ".webm",
}

func GenerateFilename(contentType string) string {
	mediaType := strings.SplitN(contentType, ";", 2)[0]
	mediaType = strings.TrimSpace(mediaType)

	ext := extOverrides[mediaType]
	if ext == "" {
		if exts, _ := mime.ExtensionsByType(mediaType); len(exts) > 0 {
			ext = exts[0]
		} else {
			parts := strings.SplitN(mediaType, "/", 2)
			if len(parts) == 2 {
				ext = "." + parts[1]
			} else {
				ext = ".bin"
			}
		}
	}
	return uuid.New().String() + ext
}
