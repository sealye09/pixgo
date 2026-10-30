package core

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// writePNG 在临时目录写一张纯色图片，返回其路径。
func writePNG(t *testing.T, dir, name string, w, h int) string {
	t.Helper()
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw := color.RGBA{R: 200, G: 100, B: 50, A: 255}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			m.Set(x, y, draw)
		}
	}
	path := filepath.Join(dir, name)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, m); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestConvertPNGToJPEG(t *testing.T) {
	dir := t.TempDir()
	src := writePNG(t, dir, "photo.png", 100, 80)

	res, err := Convert(Job{
		SourcePath:   src,
		TargetFormat: "jpeg",
		Quality:      80,
		Suffix:       "_c",
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "photo_c.jpg"); res.OutputPath != want {
		t.Errorf("输出路径 = %s, 期望 %s", res.OutputPath, want)
	}
	if res.SourceSize == 0 || res.OutputSize == 0 {
		t.Errorf("文件大小统计异常: %+v", res)
	}
	if res.Duration <= 0 {
		t.Error("耗时应大于 0")
	}

	m, err := loadImage(t, res.OutputPath)
	if err != nil {
		t.Fatal(err)
	}
	if b := m.Bounds(); b.Dx() != 100 || b.Dy() != 80 {
		t.Errorf("输出尺寸 = %v, 期望 100x80", b)
	}
}

func TestConvertResize(t *testing.T) {
	dir := t.TempDir()
	src := writePNG(t, dir, "big.png", 200, 100)

	res, err := Convert(Job{SourcePath: src, TargetFormat: "png", MaxWidth: 50})
	if err != nil {
		t.Fatal(err)
	}
	m, err := loadImage(t, res.OutputPath)
	if err != nil {
		t.Fatal(err)
	}
	if b := m.Bounds(); b.Dx() != 50 || b.Dy() != 25 {
		t.Errorf("缩放后尺寸 = %v, 期望 50x25", b)
	}
}

// TestConvertResizeHeight 验证高度约束与宽高双约束取更严的一个。
func TestConvertResizeHeight(t *testing.T) {
	dir := t.TempDir()

	// 仅高度约束：200x100 → 100x50
	src := writePNG(t, dir, "h.png", 200, 100)
	res, err := Convert(Job{SourcePath: src, TargetFormat: "png", MaxHeight: 50})
	if err != nil {
		t.Fatal(err)
	}
	m, err := loadImage(t, res.OutputPath)
	if err != nil {
		t.Fatal(err)
	}
	if b := m.Bounds(); b.Dx() != 100 || b.Dy() != 50 {
		t.Errorf("仅高度约束尺寸 = %v, 期望 100x50", b)
	}

	// 双约束取更严的：200x100 → MaxWidth 150 / MaxHeight 25 → 50x25
	src2 := writePNG(t, dir, "wh.png", 200, 100)
	res2, err := Convert(Job{
		SourcePath: src2, TargetFormat: "png", MaxWidth: 150, MaxHeight: 25,
	})
	if err != nil {
		t.Fatal(err)
	}
	m2, err := loadImage(t, res2.OutputPath)
	if err != nil {
		t.Fatal(err)
	}
	if b := m2.Bounds(); b.Dx() != 50 || b.Dy() != 25 {
		t.Errorf("双约束尺寸 = %v, 期望 50x25", b)
	}
}

func TestConvertNoUpscale(t *testing.T) {
	dir := t.TempDir()
	src := writePNG(t, dir, "small.png", 40, 30)

	res, err := Convert(Job{SourcePath: src, TargetFormat: "png", MaxWidth: 100})
	if err != nil {
		t.Fatal(err)
	}
	m, err := loadImage(t, res.OutputPath)
	if err != nil {
		t.Fatal(err)
	}
	if b := m.Bounds(); b.Dx() != 40 || b.Dy() != 30 {
		t.Errorf("小图不应放大, got %v", b)
	}
}

func TestConvertOutputDir(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out", "nested")
	src := writePNG(t, dir, "a.png", 10, 10)

	res, err := Convert(Job{SourcePath: src, TargetFormat: "png", OutputDir: out})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(res.OutputPath); err != nil {
		t.Errorf("输出文件应存在于嵌套目录: %v", err)
	}
}

func TestConvertErrors(t *testing.T) {
	dir := t.TempDir()

	t.Run("未知目标格式", func(t *testing.T) {
		src := writePNG(t, dir, "e1.png", 4, 4)
		if _, err := Convert(Job{SourcePath: src, TargetFormat: "heic"}); err == nil {
			t.Error("未知格式应报错")
		}
	})
	t.Run("损坏的源文件", func(t *testing.T) {
		src := filepath.Join(dir, "broken.png")
		if err := os.WriteFile(src, []byte("not a png at all"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := Convert(Job{SourcePath: src, TargetFormat: "jpeg"}); err == nil {
			t.Error("损坏文件应报错")
		}
	})
	t.Run("不存在的源文件", func(t *testing.T) {
		if _, err := Convert(Job{
			SourcePath:   filepath.Join(dir, "missing.png"),
			TargetFormat: "jpeg",
		}); err == nil {
			t.Error("不存在的文件应报错")
		}
	})
}

func TestSimulateFrom(t *testing.T) {
	dir := t.TempDir()
	src := writePNG(t, dir, "sim.png", 64, 48)

	m, err := DecodeFile(src)
	if err != nil {
		t.Fatal(err)
	}
	out, size, err := SimulateFrom(Resize(m, 32, 0), "jpeg", 80)
	if err != nil {
		t.Fatal(err)
	}
	if size <= 0 {
		t.Error("编码字节数应大于 0")
	}
	if b := out.Bounds(); b.Dx() != 32 || b.Dy() != 24 {
		t.Errorf("模拟输出尺寸 = %v, 期望 32x24", b)
	}
}

func TestCropImg(t *testing.T) {
	dir := t.TempDir()
	src := writePNG(t, dir, "crop.png", 100, 80)

	m, err := DecodeFile(src)
	if err != nil {
		t.Fatal(err)
	}
	// 裁剪右下 50x40 区域
	r := image.Rect(50, 40, 100, 80)
	cropped := CropImg(m, r)
	if b := cropped.Bounds(); b.Dx() != 50 || b.Dy() != 40 {
		t.Fatalf("裁剪后尺寸 = %v, 期望 50x40", b)
	}
	// 超出范围自动求交
	partial := CropImg(m, image.Rect(90, 70, 200, 200))
	if b := partial.Bounds(); b.Dx() != 10 || b.Dy() != 10 {
		t.Errorf("越界裁剪应与图像求交, got %v", b)
	}

	// Convert 带 Crop 的输出应与裁剪尺寸一致
	res, err := Convert(Job{
		SourcePath:   src,
		TargetFormat: "png",
		Crop:         &r,
	})
	if err != nil {
		t.Fatal(err)
	}
	out, err := loadImage(t, res.OutputPath)
	if err != nil {
		t.Fatal(err)
	}
	if b := out.Bounds(); b.Dx() != 50 || b.Dy() != 40 {
		t.Errorf("转换输出尺寸 = %v, 期望 50x40", b)
	}
}

func TestRun(t *testing.T) {
	dir := t.TempDir()
	var jobs []Job
	for _, name := range []string{"1.png", "2.png", "3.png", "4.png", "5.png"} {
		jobs = append(jobs, Job{
			SourcePath:   writePNG(t, dir, name, 20, 20),
			TargetFormat: "jpeg",
			Quality:      70,
		})
	}

	seen := map[int]bool{}
	Run(jobs, 2, func(o Outcome) {
		if o.Err != "" {
			t.Errorf("任务 %d 失败: %s", o.Index, o.Err)
		}
		if seen[o.Index] {
			t.Errorf("任务 %d 被重复汇报", o.Index)
		}
		seen[o.Index] = true
	})
	if len(seen) != len(jobs) {
		t.Errorf("汇报的任务数 = %d, 期望 %d", len(seen), len(jobs))
	}
}
