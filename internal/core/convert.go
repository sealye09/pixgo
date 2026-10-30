package core

import (
	"fmt"
	"image"
	"io"
	"os"
	"path/filepath"
	"pixgo/internal/imgfmt"
	"strings"
	"time"

	"golang.org/x/image/draw"
)

// Convert 执行单个任务：读取源文件，解码，可选缩放，编码并写出。
// 返回的 Result 中统计信息已填充。
func Convert(j Job) (Result, error) {
	start := time.Now()

	src, err := os.Stat(j.SourcePath)
	if err != nil {
		return Result{}, fmt.Errorf("读取源文件失败: %w", err)
	}
	f, err := os.Open(j.SourcePath)
	if err != nil {
		return Result{}, fmt.Errorf("打开源文件失败: %w", err)
	}
	defer func() { _ = f.Close() }()

	m, err := decodeImage(f, filepath.Ext(j.SourcePath))
	if err != nil {
		return Result{}, fmt.Errorf("解码 %s 失败: %w", filepath.Base(j.SourcePath), err)
	}

	m = resizeToMaxWidth(m, j.MaxWidth)

	target, ok := imgfmt.ByName(j.TargetFormat)
	if !ok {
		return Result{}, fmt.Errorf("未知的目标格式: %s", j.TargetFormat)
	}
	enc, err := imgfmt.EncoderOf(target.Name)
	if err != nil {
		return Result{}, err
	}

	outPath, err := outputPath(j, target.Ext())
	if err != nil {
		return Result{}, err
	}
	out, err := os.Create(outPath)
	if err != nil {
		return Result{}, fmt.Errorf("创建输出文件失败: %w", err)
	}
	if err := enc(out, m, imgfmt.EncodeOptions{Quality: j.Quality}); err != nil {
		_ = out.Close()
		return Result{}, fmt.Errorf("编码 %s 失败: %w", target.Name, err)
	}
	if err := out.Close(); err != nil {
		return Result{}, fmt.Errorf("写出 %s 失败: %w", outPath, err)
	}

	info, err := os.Stat(outPath)
	if err != nil {
		return Result{}, fmt.Errorf("查询输出文件失败: %w", err)
	}
	return Result{
		OutputPath: outPath,
		SourceSize: src.Size(),
		OutputSize: info.Size(),
		Duration:   time.Since(start),
	}, nil
}

// decodeImage 优先按扩展名选择解码器，未注册的扩展名退回嗅探解码。
func decodeImage(r io.Reader, ext string) (image.Image, error) {
	if _, ok := imgfmt.ByExtension(ext); ok {
		dec, err := imgfmt.DecoderOf(mustFormatName(ext))
		if err == nil {
			m, decErr := dec(r)
			if decErr == nil {
				return m, nil
			}
			// 按扩展名解码失败时不做嗅探重试：扩展名与内容不符本身值得报错。
			return nil, decErr
		}
	}
	m, _, err := image.Decode(r)
	return m, err
}

func mustFormatName(ext string) string {
	f, _ := imgfmt.ByExtension(ext)
	return f.Name
}

// resizeToMaxWidth 在超出最大宽度时按比例缩小，使用 Catmull-Rom 保证缩放质量。
func resizeToMaxWidth(m image.Image, maxWidth int) image.Image {
	if maxWidth <= 0 {
		return m
	}
	b := m.Bounds()
	if b.Dx() <= maxWidth {
		return m
	}
	newW := maxWidth
	newH := b.Dy() * maxWidth / b.Dx()
	if newH < 1 {
		newH = 1
	}
	dst := image.NewNRGBA(image.Rect(0, 0, newW, newH))
	draw.CatmullRom.Scale(dst, dst.Bounds(), m, b, draw.Over, nil)
	return dst
}

// outputPath 组合输出路径：输出目录（默认源目录）+ 原名 + 后缀 + 目标扩展名。
func outputPath(j Job, targetExt string) (string, error) {
	dir := filepath.Dir(j.SourcePath)
	if j.OutputDir != "" {
		dir = j.OutputDir
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", fmt.Errorf("创建输出目录失败: %w", err)
		}
	}
	suffix := j.Suffix
	if suffix == "" {
		suffix = DefaultSuffix
	}
	base := strings.TrimSuffix(filepath.Base(j.SourcePath), filepath.Ext(j.SourcePath))
	return filepath.Join(dir, base+suffix+targetExt), nil
}
