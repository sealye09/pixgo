// Package core 实现图片转换管线：解码 → 可选缩放 → 编码。
// Job 是纯输入数据，不含任何 UI 依赖，可独立测试。
package core

import (
	"image"
	"time"
)

// Job 描述一次图片转换。输入字段由调用方在提交前设置且不再修改，
// 输出通过 Run 的回调返回，因此任务对象在并发执行期间保持只读。
type Job struct {
	// SourcePath 是源图片路径。
	SourcePath string
	// TargetFormat 是目标格式的注册名（imgfmt.Format.Name）。
	TargetFormat string
	// Quality 是编码质量 1-100，0 表示默认；仅对支持质量的格式生效。
	Quality int
	// MaxWidth 与 MaxHeight 是输出图片的最大宽/高（像素），超出则等比缩小
	// 约束到范围内（不放大）；两者均为 0 表示不缩放。
	MaxWidth  int
	MaxHeight int
	// Crop 是在源图上裁剪的区域（像素坐标）；nil 表示不裁剪。
	Crop *image.Rectangle
	// Suffix 追加在输出文件名（不含扩展名）之后；空串使用 DefaultSuffix。
	Suffix string
	// OutputDir 是输出目录；空表示与源文件同目录。
	OutputDir string
}

// DefaultSuffix 是未指定 Suffix 时追加到输出文件名的后缀，避免覆盖原图。
const DefaultSuffix = "_pixgo"

// Result 是一个成功任务的统计。
type Result struct {
	OutputPath string
	SourceSize int64
	OutputSize int64
	Duration   time.Duration
}

// Outcome 是单个任务的结果；Err 非空表示失败。
type Outcome struct {
	Index int
	Res   Result
	Err   string
}
