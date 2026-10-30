package app

import (
	"path/filepath"
	"pixgo/internal/core"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// 视图测试无需窗口：ui.NewTester 在内存中渲染帧并模拟点击。
func TestViewInitial(t *testing.T) {
	a := New()
	tt := ui.NewTester(a.view, 720, 540)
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
	tt := ui.NewTester(a.view, 720, 540)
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
	tt := ui.NewTester(a.view, 720, 540)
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
	tt := ui.NewTester(a.view, 720, 540)
	if !tt.HasText("2.0 MB → 512 KB（-75%）") {
		t.Errorf("应显示压缩统计, texts %q", tt.Texts())
	}
}

func TestFormatNames(t *testing.T) {
	names := FormatNames()
	want := "BMP,GIF,JPEG,PNG,TIFF" // 字典序，注册表契约保证稳定
	if got := strings.Join(names, ","); got != want {
		t.Errorf("FormatNames() = %q, 期望 %q", got, want)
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
