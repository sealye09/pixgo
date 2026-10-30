package imgfmt

import (
	"image"
	"io"

	"golang.org/x/image/webp"
)

func init() {
	Register(Format{
		Name:       "webp",
		Extensions: []string{".webp"},
		MimeType:   "image/webp",
		// WebP 暂只支持解码（作为来源），编码需要 cgo libwebp，留待后续接入。
		Decodable: true,
		Encodable: false,
	}, nil, decodeWebP)
}

func decodeWebP(r io.Reader) (image.Image, error) { return webp.Decode(r) }
