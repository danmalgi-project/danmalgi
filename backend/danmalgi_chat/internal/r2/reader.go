package r2

import "bytes"

func newBytesReader(b []byte) *bytes.Reader {
	return bytes.NewReader(b)
}
