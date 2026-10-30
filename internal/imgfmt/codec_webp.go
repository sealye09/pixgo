package imgfmt

import (
	"fmt"
	"image"
	"io"

	"github.com/HugoSmits86/nativewebp"
	"golang.org/x/image/webp"
)

// vp8lMaxDim 是 VP8L 无损格式的最大边长（宽或高）。
const vp8lMaxDim = 1<<14 - 1

func init() {
	Register(Format{
		Name:       "webp",
		Extensions: []string{".webp"},
		MimeType:   "image/webp",
		Decodable:  true,
		// 编码为无损 VP8L（纯 Go 实现 nativewebp，无 cgo）；
		// 有损 VP8 需 cgo libwebp，暂不支持。
		Encodable: true,
	}, encodeWebP, decodeWebP)
}

func encodeWebP(w io.Writer, m image.Image, _ EncodeOptions) error {
	b := m.Bounds()
	if b.Dx() > vp8lMaxDim || b.Dy() > vp8lMaxDim {
		return fmt.Errorf("WebP 最大支持 %d×%d，当前 %d×%d，可设置「最大宽度」缩小后再试",
			vp8lMaxDim, vp8lMaxDim, b.Dx(), b.Dy())
	}
	// CompressionLevel 用默认值（nil Options = DefaultCompression）。
	return nativewebp.Encode(w, m, nil)
}

func decodeWebP(r io.Reader) (image.Image, error) { return webp.Decode(r) }
