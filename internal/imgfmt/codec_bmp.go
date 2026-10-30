package imgfmt

import (
	"image"
	"io"

	"golang.org/x/image/bmp"
)

func init() {
	Register(Format{
		Name:       "bmp",
		Extensions: []string{".bmp"},
		MimeType:   "image/bmp",
		Decodable:  true,
		Encodable:  true,
	}, encodeBMP, decodeBMP)
}

func encodeBMP(w io.Writer, m image.Image, _ EncodeOptions) error {
	return bmp.Encode(w, m)
}

func decodeBMP(r io.Reader) (image.Image, error) { return bmp.Decode(r) }
