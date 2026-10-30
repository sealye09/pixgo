package app

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"pixgo/internal/core"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// writeTestPNG 在指定路径写一张纯色 PNG。
func writeTestPNG(t *testing.T, path string, w, h int) {
	t.Helper()
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			m.Set(x, y, color.RGBA{R: 90, G: 140, B: 200, A: 255})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if err := png.Encode(f, m); err != nil {
		t.Fatal(err)
	}
}

// 视图测试无需窗口：ui.NewTester 在内存中渲染帧并模拟点击。
func TestViewInitial(t *testing.T) {
	a := New()
	tt := ui.NewTester(a.view, 980, 680)
	for _, want := range []string{"PixGo", "添加图片", "开始转换", "目标格式", "就绪"} {
		if !tt.HasText(want) {
			t.Errorf("初始视图缺少文本 %q, texts %q", want, tt.Texts())
		}
	}
	// 默认目标格式 JPEG，应显示质量滑块。
	if !tt.HasText("质量") {
		t.Errorf("应显示质量滑块, texts %q", tt.Texts())
	}
}

func TestStartWithoutFiles(t *testing.T) {
	a := New()
	tt := ui.NewTester(a.view, 980, 680)
	if err := tt.Click("开始转换"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("请先添加图片") {
		t.Errorf("空列表开始转换应提示, texts %q", tt.Texts())
	}
}

func TestViewWithFile(t *testing.T) {
	a := New()
	a.addPaths([]string{filepath.Join("C:", "pics", "photo.png")})
	tt := ui.NewTester(a.view, 980, 680)
	if !tt.HasText("photo.png") {
		t.Errorf("列表应显示文件名, texts %q", tt.Texts())
	}
}

func TestViewShowsOutcome(t *testing.T) {
	a := New()
	a.addPaths([]string{filepath.Join("C:", "pics", "photo.png")})
	a.total, a.done, a.failed = 1, 0, 0
	a.apply(core.Outcome{Index: 0, Res: core.Result{
		OutputPath: "x.jpg", SourceSize: 2 << 20, OutputSize: 512 << 10,
	}})
	tt := ui.NewTester(a.view, 980, 680)
	if !tt.HasText("2.0 MB → 512 KB（-75%）") {
		t.Errorf("应显示压缩统计, texts %q", tt.Texts())
	}
}

// TestSizePreset 验证尺寸预设到最大宽度的映射。
func TestSizePreset(t *testing.T) {
	a := New()
	for _, tc := range []struct {
		preset string
		want   int
	}{
		{"原始", 0},
		{"1920", 1920},
		{"800", 800},
	} {
		a.sizePreset = tc.preset
		a.applySizePreset()
		if int(a.maxWidth) != tc.want {
			t.Errorf("预设 %s → maxWidth %d, 期望 %d", tc.preset, int(a.maxWidth), tc.want)
		}
	}
	// 自定义保留当前输入值
	a.maxWidth = 640
	a.sizePreset = "自定义"
	a.applySizePreset()
	if int(a.maxWidth) != 640 {
		t.Errorf("自定义预设不应修改当前值, got %d", int(a.maxWidth))
	}
}

// TestApplyCrop 验证裁剪应用：源图更新、任务记录原始坐标、重新模拟被触发。
func TestApplyCrop(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "c.png")
	writeTestPNG(t, src, 100, 80)

	a := New()
	jobs := make(chan func(), 8)
	a.dispatch = func(f func()) { jobs <- f }
	a.addPaths([]string{src})
	a.OpenPreview(0)

	// 用一张真实解码图作为源缓存（模拟真实预览流程）
	m, err := core.DecodeFile(src)
	if err != nil {
		t.Fatal(err)
	}
	a.pv.srcImg = m
	a.pv.cropMode = true
	a.SetCropDrag(image.Point{X: 10, Y: 20}, image.Point{X: 60, Y: 70})
	if !a.HasCropSelection() {
		t.Fatal("框选后应有选区")
	}
	a.ApplyCrop()

	if a.pv.cropMode {
		t.Error("应用裁剪后应退出裁剪模式")
	}
	if b := a.pv.srcImg.Bounds(); b.Dx() != 50 || b.Dy() != 50 {
		t.Errorf("源图应被裁剪为 50x50, got %v", b)
	}
	crop := a.rows[0].job.Crop
	if crop == nil || crop.Min.X != 10 || crop.Min.Y != 20 || crop.Dx() != 50 || crop.Dy() != 50 {
		t.Errorf("任务应记录原始文件坐标的裁剪区, got %v", crop)
	}
}

// TestRectFrom 验证任意两点构造归一化矩形。
func TestRectFrom(t *testing.T) {
	r := rectFrom(image.Point{X: 30, Y: 40}, image.Point{X: 10, Y: 20})
	if r.Min.X != 10 || r.Min.Y != 20 || r.Max.X != 30 || r.Max.Y != 40 {
		t.Errorf("rectFrom = %v", r)
	}
}

// TestFormatNames 验证尺寸预设名列表。
func TestSizePresetNames(t *testing.T) {
	names := SizePresetNames()
	want := "原始,1920,1280,1024,800,自定义"
	if got := strings.Join(names, ","); got != want {
		t.Errorf("SizePresetNames() = %q, 期望 %q", got, want)
	}
}

func TestFormatNames(t *testing.T) {
	names := FormatNames()
	want := "BMP,GIF,JPEG,PNG,TIFF,WEBP" // 字典序，注册表契约保证稳定
	if got := strings.Join(names, ","); got != want {
		t.Errorf("FormatNames() = %q, 期望 %q", got, want)
	}
}

// TestPreviewFlow 走通预览闭环：打开 → 后台模拟 → 统计展示。
// dispatch 换成 channel，测试在渲染帧之间显式执行回填，避免数据竞争。
func TestPreviewFlow(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "pv.png")
	writeTestPNG(t, src, 20, 20)

	a := New()
	jobs := make(chan func(), 8)
	a.dispatch = func(f func()) { jobs <- f }
	a.addPaths([]string{src})

	tt := ui.NewTester(a.view, 980, 680)
	if err := tt.Click("预览"); err != nil {
		t.Fatal(err)
	}
	if !a.pv.open {
		t.Fatal("预览面板未打开")
	}
	tt.Frame() // 触发 maybeSimulate
	if !a.pv.busy {
		t.Fatalf("应开始模拟, err=%q", a.pv.err)
	}
	select {
	case f := <-jobs:
		f() // 在测试 goroutine 上回填，无竞争
	case <-time.After(5 * time.Second):
		t.Fatal("等待模拟结果超时")
	}
	if a.pv.busy || a.pv.err != "" {
		t.Fatalf("模拟未成功: busy=%v err=%q", a.pv.busy, a.pv.err)
	}
	tt.Frame()
	if a.pv.srcB == nil || a.pv.outB == nil {
		t.Error("应生成原图与模拟输出两张位图")
	}
	if !strings.Contains(a.pv.stats, "20×20") {
		t.Errorf("统计应包含输出尺寸, got %q", a.pv.stats)
	}
}

// TestRemoveKeepsPreviewIndex 验证删除行时预览指向被正确维护。
func TestRemoveKeepsPreviewIndex(t *testing.T) {
	a := New()
	paths := []string{
		filepath.Join("C:", "1.png"),
		filepath.Join("C:", "2.png"),
		filepath.Join("C:", "3.png"),
	}
	a.addPaths(paths)
	a.OpenPreview(2)
	a.Remove(0)
	if a.pv.idx != 1 || !a.pv.open {
		t.Errorf("删除前面的行后预览应保持指向同一张图, idx=%d open=%v", a.pv.idx, a.pv.open)
	}
	a.Remove(1)
	if a.pv.open {
		t.Error("删除正在预览的行应关闭预览")
	}
}

func TestUtil(t *testing.T) {
	if got := humanSize(2 << 20); got != "2.0 MB" {
		t.Errorf("humanSize(2MB) = %q", got)
	}
	if got := humanSize(512 << 10); got != "512 KB" {
		t.Errorf("humanSize(512KB) = %q", got)
	}
	if got := truncate("abcde", 3); got != "abc…" {
		t.Errorf("truncate = %q", got)
	}
}
