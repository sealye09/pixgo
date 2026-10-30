package imgfmt

import (
	"image"
	"image/jpeg"
	"io"
)

func init() {
	Register(Format{
		Name:             "jpeg",
		Extensions:       []string{".jpg", ".jpeg"},
		MimeType:         "image/jpeg",
		Decodable:        true,
		Encodable:        true,
		QualitySupported: true,
	}, encodeJPEG, decodeJPEG)
}

func encodeJPEG(w io.Writer, m image.Image, opts EncodeOptions) error {
	return jpeg.Encode(w, m, &jpeg.Options{Quality: qualityOrDefault(opts.Quality)})
}

func decodeJPEG(r io.Reader) (image.Image, error) { return jpeg.Decode(r) }
