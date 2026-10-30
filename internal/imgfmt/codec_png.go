package imgfmt

import (
	"image"
	"image/png"
	"io"
)

func init() {
	Register(Format{
		Name:       "png",
		Extensions: []string{".png"},
		MimeType:   "image/png",
		Decodable:  true,
		Encodable:  true,
	}, encodePNG, decodePNG)
}

func encodePNG(w io.Writer, m image.Image, _ EncodeOptions) error {
	return png.Encode(w, m)
}

func decodePNG(r io.Reader) (image.Image, error) { return png.Decode(r) }
