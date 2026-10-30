package imgfmt

import (
	"image"
	"io"

	"golang.org/x/image/tiff"
)

func init() {
	Register(Format{
		Name:       "tiff",
		Extensions: []string{".tif", ".tiff"},
		MimeType:   "image/tiff",
		Decodable:  true,
		Encodable:  true,
	}, encodeTIFF, decodeTIFF)
}

func encodeTIFF(w io.Writer, m image.Image, _ EncodeOptions) error {
	// Deflate 无损压缩，兼顾体积与兼容性。
	return tiff.Encode(w, m, &tiff.Options{Compression: tiff.Deflate})
}

func decodeTIFF(r io.Reader) (image.Image, error) { return tiff.Decode(r) }
