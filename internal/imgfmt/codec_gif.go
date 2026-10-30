package imgfmt

import (
	"image"
	"image/gif"
	"io"
)

func init() {
	Register(Format{
		Name:       "gif",
		Extensions: []string{".gif"},
		MimeType:   "image/gif",
		// GIF 只解码首帧；动图转换会丢失动画（见 README 已知限制）。
		Decodable: true,
		Encodable: true,
	}, encodeGIF, decodeGIF)
}

func encodeGIF(w io.Writer, m image.Image, _ EncodeOptions) error {
	return gif.Encode(w, m, nil)
}

func decodeGIF(r io.Reader) (image.Image, error) { return gif.Decode(r) }
