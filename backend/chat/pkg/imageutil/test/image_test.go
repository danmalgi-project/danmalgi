package test

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"testing"

	"github.com/danmalgi-project/danmalgi-chat-server/pkg/imageutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func makeJPEG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 10, 10))
	img.Set(0, 0, color.RGBA{255, 0, 0, 255})
	var buf bytes.Buffer
	require.NoError(t, jpeg.Encode(&buf, img, nil))
	return buf.Bytes()
}

func makePNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 10, 10))
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, img))
	return buf.Bytes()
}

func makeGIF(t *testing.T) []byte {
	t.Helper()
	img := image.NewPaletted(image.Rect(0, 0, 10, 10), []color.Color{color.White, color.Black})
	var buf bytes.Buffer
	require.NoError(t, gif.Encode(&buf, img, nil))
	return buf.Bytes()
}

func TestImage_ToWebP_JPEG_Success(t *testing.T) {
	img := imageutil.NewImage(makeJPEG(t), "image/jpeg")
	result, err := img.ToWebP()

	require.NoError(t, err)
	assert.Equal(t, "image/webp", result.ContentType)
	assert.NotEmpty(t, result.Data)
	// WebP 파일은 "RIFF" 시그니처로 시작함
	assert.Equal(t, []byte("RIFF"), result.Data[:4])
}

func TestImage_ToWebP_PNG_Success(t *testing.T) {
	img := imageutil.NewImage(makePNG(t), "image/png")
	result, err := img.ToWebP()

	require.NoError(t, err)
	assert.Equal(t, "image/webp", result.ContentType)
	assert.Equal(t, []byte("RIFF"), result.Data[:4])
}

func TestImage_ToWebP_GIF_Success(t *testing.T) {
	img := imageutil.NewImage(makeGIF(t), "image/gif")
	result, err := img.ToWebP()

	require.NoError(t, err)
	assert.Equal(t, "image/webp", result.ContentType)
	assert.Equal(t, []byte("RIFF"), result.Data[:4])
}

func TestImage_ToWebP_InvalidData_Error(t *testing.T) {
	img := imageutil.NewImage([]byte("not-an-image"), "image/jpeg")
	_, err := img.ToWebP()

	require.Error(t, err)
}

func TestImage_IsConvertible_ImageTypes(t *testing.T) {
	cases := []struct {
		contentType string
		want        bool
	}{
		{"image/jpeg", true},
		{"image/png", true},
		{"image/gif", true},
		{"image/webp", false}, // 이미 WebP이므로 변환 불필요
		{"video/mp4", false},
		{"video/webm", false},
	}

	for _, tc := range cases {
		img := imageutil.NewImage(nil, tc.contentType)
		assert.Equal(t, tc.want, img.IsConvertible(), "contentType: %s", tc.contentType)
	}
}
