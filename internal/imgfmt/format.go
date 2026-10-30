// Package imgfmt 定义图像格式的注册表。每种格式以 codec 形式在本包内
// 通过 init 注册，新增格式只需新增一个文件并调用 Register，管线与 UI 无需改动。
package imgfmt

import (
	"image"
	"io"
)

// Format 描述一种图像格式的名称、扩展名与编解码能力。
type Format struct {
	// Name 是注册表中的规范名，如 "jpeg"。
	Name string
	// Extensions 是小写、含点的文件扩展名；第一个作为输出时的默认扩展名。
	Extensions []string
	// MimeType 是 IANA 媒体类型，如 "image/jpeg"。
	MimeType string
	// Decodable 表示支持从该格式解码。
	Decodable bool
	// Encodable 表示支持编码为该格式。
	Encodable bool
	// QualitySupported 表示编码支持 1-100 的质量参数。
	QualitySupported bool
}

// Ext 返回该格式的默认扩展名（含点）。
func (f Format) Ext() string { return f.Extensions[0] }

// EncodeOptions 是编码参数，零值表示使用各格式的默认设置。
type EncodeOptions struct {
	// Quality 取值 1-100，仅对 QualitySupported 的格式生效；0 表示默认。
	Quality int
}

// Encoder 将图像以该格式写入 w。
type Encoder func(w io.Writer, m image.Image, opts EncodeOptions) error

// Decoder 从 r 解码图像。
type Decoder func(r io.Reader) (image.Image, error)

// defaultQuality 是质量参数未设置或非法时的默认值。
const defaultQuality = 85

// qualityOrDefault 把用户给定的质量修正到 [1,100]，非法或未设置时返回默认值。
func qualityOrDefault(q int) int {
	if q <= 0 || q > 100 {
		return defaultQuality
	}
	return q
}
