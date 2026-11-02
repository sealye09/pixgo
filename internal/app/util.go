package app

import (
	"fmt"
	"pixgo/internal/imgfmt"
	"strings"
)

// decodableExts 返回全部可解码扩展名（不含点），供文件对话框过滤。
func decodableExts() []string {
	var exts []string
	for _, f := range imgfmt.Formats() {
		if !f.Decodable {
			continue
		}
		for _, ext := range f.Extensions {
			exts = append(exts, strings.TrimPrefix(ext, "."))
		}
	}
	return exts
}

// humanSize 把字节数格式化为人类可读文本。
func humanSize(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

// savedPercent 计算压缩节省的百分比；输出反而变大时返回负数。
func savedPercent(src, out int64) int64 {
	if src <= 0 {
		return 0
	}
	return (src - out) * 100 / src
}

// savedPercentText 把节省比例格式化为带符号文本：变小为 -N%，变大为 +N%。
func savedPercentText(src, out int64) string {
	pct := savedPercent(src, out)
	sign := "-"
	if pct < 0 {
		sign, pct = "+", -pct
	}
	return fmt.Sprintf("%s%d%%", sign, pct)
}

// truncate 按 rune 截断过长文本并加省略号。
func truncate(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}
