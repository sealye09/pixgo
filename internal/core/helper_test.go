package core

import (
	"image"
	"os"
	"testing"
)

// loadImage 读回一张图片供断言使用（按内容嗅探格式，兼容任意输出格式）。
func loadImage(t *testing.T, path string) (image.Image, error) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	m, _, err := image.Decode(f)
	return m, err
}
