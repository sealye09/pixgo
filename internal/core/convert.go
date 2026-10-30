package core

import (
	"bytes"
	"fmt"
	"image"
	imgdraw "image/draw"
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

	if j.Crop != nil {
		m = CropImg(m, *j.Crop)
	}
	m = resizeToFit(m, j.MaxWidth, j.MaxHeight)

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

// DecodeFile 解码磁盘上的图片文件（按扩展名选解码器，未注册则嗅探）。
func DecodeFile(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("打开文件失败: %w", err)
	}
	defer func() { _ = f.Close() }()
	m, err := decodeImage(f, filepath.Ext(path))
	if err != nil {
		return nil, fmt.Errorf("解码 %s 失败: %w", filepath.Base(path), err)
	}
	return m, nil
}

// Resize 等比缩小到 maxW×maxH 约束内；两个约束均可为 0（不生效），不放大。
func Resize(m image.Image, maxW, maxH int) image.Image {
	return resizeToFit(m, maxW, maxH)
}

// CropImg 裁剪图像到指定区域（自动与图像范围求交），返回重定位到原点的新图像。
func CropImg(m image.Image, r image.Rectangle) image.Image {
	r = r.Intersect(m.Bounds())
	if r.Empty() {
		return m
	}
	dst := image.NewNRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	imgdraw.Draw(dst, dst.Bounds(), m, r.Min, imgdraw.Src)
	return dst
}

// resizeToFit 等比缩小，使图像同时落入 maxW 与 maxH 约束（仅缩小不放大）。
func resizeToFit(m image.Image, maxW, maxH int) image.Image {
	if maxW <= 0 && maxH <= 0 {
		return m
	}
	b := m.Bounds()
	s := 1.0
	if maxW > 0 && b.Dx() > maxW {
		s = min(s, float64(maxW)/float64(b.Dx()))
	}
	if maxH > 0 && b.Dy() > maxH {
		s = min(s, float64(maxH)/float64(b.Dy()))
	}
	if s >= 1 {
		return m
	}
	newW := max(int(float64(b.Dx())*s), 1)
	newH := max(int(float64(b.Dy())*s), 1)
	dst := image.NewNRGBA(image.Rect(0, 0, newW, newH))
	draw.CatmullRom.Scale(dst, dst.Bounds(), m, b, draw.Over, nil)
	return dst
}

// SimulateFrom 用目标格式与质量把已解码图像编码到内存后再解码回来，
// 返回结果图像与编码字节数，供预览对比；不写出文件。
func SimulateFrom(m image.Image, target string, quality int) (image.Image, int64, error) {
	enc, err := imgfmt.EncoderOf(target)
	if err != nil {
		return nil, 0, err
	}
	var buf bytes.Buffer
	if err := enc(&buf, m, imgfmt.EncodeOptions{Quality: quality}); err != nil {
		return nil, 0, fmt.Errorf("编码 %s 失败: %w", target, err)
	}
	size := int64(buf.Len())
	// 解码会消费 buf，字节数须在回读前取出。
	out, _, err := image.Decode(&buf)
	if err != nil {
		return nil, 0, fmt.Errorf("回读 %s 失败: %w", target, err)
	}
	return out, size, nil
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
