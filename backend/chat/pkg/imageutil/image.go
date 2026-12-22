package imageutil

import (
	"bytes"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"strings"

	"github.com/chai2010/webp"
)

type Image struct {
	Data        []byte
	ContentType string
}

func NewImage(data []byte, contentType string) *Image {
	return &Image{Data: data, ContentType: contentType}
}

// IsConvertible은 image/webp가 아닌 이미지 타입인 경우 true를 반환한다.
func (img *Image) IsConvertible() bool {
	return strings.HasPrefix(img.ContentType, "image/") && img.ContentType != "image/webp"
}

// ToWebP는 이미지 데이터를 WebP로 변환한 새 Image를 반환한다.
func (img *Image) ToWebP() (*Image, error) {
	decoded, _, err := image.Decode(bytes.NewReader(img.Data))
	if err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	if err := webp.Encode(&buf, decoded, &webp.Options{Lossless: false, Quality: 80}); err != nil {
		return nil, err
	}

	return &Image{Data: buf.Bytes(), ContentType: "image/webp"}, nil
}
