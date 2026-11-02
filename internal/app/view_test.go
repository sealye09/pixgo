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

// TestLayoutFitsMinimumWindow 验证最小窗口（含进度条）下各区块仍按
// 标题 → 工作区 → 设置 → 操作栏的顺序排列，且底部按钮不被推出窗口。
func TestLayoutFitsMinimumWindow(t *testing.T) {
	a := New()
	a.addPaths([]string{filepath.Join("C:", "pics", "photo.png")})
	a.total, a.done = 3, 1 // 显示进度行

	const w, h = 880, 640
	tt := ui.NewTester(a.view, w, h)

	names := []string{"PixGo", "photo.png", "目标格式", "开始转换"}
	rects := make([]ui.Rect, len(names))
	for i, name := range names {
		r, ok := tt.Find(name)
		if !ok {
			t.Fatalf("找不到 %q, texts %q", name, tt.Texts())
		}
		rects[i] = r
	}
	for i := 1; i < len(rects); i++ {
		if rects[i].Y < rects[i-1].Y {
			t.Errorf("%q 应在 %q 下方: %v < %v", names[i], names[i-1], rects[i], rects[i-1])
		}
	}
	last := rects[len(rects)-1]
	if last.Y < 0 || last.Y+last.H > h {
		t.Errorf("底部按钮超出窗口: %v, 窗口高 %d", last, h)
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
	// 输出反而变大时显示加号。
	a.apply(core.Outcome{Index: 0, Res: core.Result{
		OutputPath: "x.png", SourceSize: 1000, OutputSize: 1250,
	}})
	tt.Frame()
	if !tt.HasText("1000 B → 1 KB（+25%）") {
		t.Errorf("输出变大时应显示 +25%%, texts %q", tt.Texts())
	}
}

// TestSizePreset 验证尺寸预设到输出宽高的映射（高度按源图长宽比联动）。
func TestSizePreset(t *testing.T) {
	a := New()
	st := defaultSettings()
	st.srcW, st.srcH = 200, 100 // 2:1
	for _, tc := range []struct {
		preset string
		wantW  int
		wantH  int
	}{
		{"原始", 0, 0},
		{"1920", 1920, 960},
		{"800", 800, 400},
	} {
		st.sizePreset = tc.preset
		a.applySizePreset(&st)
		if int(st.maxWidth) != tc.wantW || int(st.maxHeight) != tc.wantH {
			t.Errorf("预设 %s → %dx%d, 期望 %dx%d",
				tc.preset, int(st.maxWidth), int(st.maxHeight), tc.wantW, tc.wantH)
		}
	}
	// 自定义以原始尺寸为起点
	st.sizePreset = "自定义"
	a.applySizePreset(&st)
	if int(st.maxWidth) != 200 || int(st.maxHeight) != 100 {
		t.Errorf("自定义预设应以原始尺寸为起点, got %dx%d", int(st.maxWidth), int(st.maxHeight))
	}
	// 源图尺寸未知时预设只设宽度
	st2 := defaultSettings()
	st2.sizePreset = "800"
	a.applySizePreset(&st2)
	if int(st2.maxWidth) != 800 || int(st2.maxHeight) != 0 {
		t.Errorf("未知尺寸时预设应只设宽度, got %dx%d", int(st2.maxWidth), int(st2.maxHeight))
	}
	// 源图尺寸未知时，自定义保持当前值
	st2.maxWidth, st2.maxHeight = 640, 320
	st2.sizePreset = "自定义"
	a.applySizePreset(&st2)
	if int(st2.maxWidth) != 640 || int(st2.maxHeight) != 320 {
		t.Errorf("未知尺寸时自定义应保持当前值, got %dx%d", int(st2.maxWidth), int(st2.maxHeight))
	}
	// 手动编辑联动
	st3 := defaultSettings()
	st3.srcW, st3.srcH = 300, 150
	st3.maxWidth = 100
	st3.maxHeight = a.heightFor(&st3, st3.maxWidth)
	if int(st3.maxHeight) != 50 {
		t.Errorf("heightFor = %d, 期望 50", int(st3.maxHeight))
	}
	if int(a.widthFor(&st3, 50)) != 100 {
		t.Errorf("widthFor = %d, 期望 100", int(a.widthFor(&st3, 50)))
	}
}

// TestApplyCrop 验证裁剪应用：源图更新、任务记录原始坐标、单张时联动尺寸刷新。
func TestApplyCrop(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "c.png")
	writeTestPNG(t, src, 100, 80)

	a := New()
	jobs := make(chan func(), 8)
	a.dispatch = func(f func()) { jobs <- f }
	a.addPaths([]string{src})
	a.OpenCrop(0)
	if a.pv.tab != 1 {
		t.Fatal("列表裁剪按钮应打开裁剪页")
	}

	// 用一张真实解码图作为源缓存（模拟真实预览流程）
	m, err := core.DecodeFile(src)
	if err != nil {
		t.Fatal(err)
	}
	a.pv.srcImg = m
	a.ensureCropBox() // 默认框应为整张图（未设置输出宽高）
	if b := a.pv.cropRect; b != m.Bounds() {
		t.Fatalf("默认选区应为整张图, got %v", b)
	}
	// 模拟拖动 west 边把选区左边缘拖到像素 x=10：
	// imageFitRect 留边后按 Contain 映射，把目标像素换算为画布屏幕坐标。
	dr := imageFitRect(ui.Rect{X: 0, Y: 0, W: 100, H: 80}, m.Bounds())
	x := dr.X + dr.W*10/100
	a.pv.crop.mode = cropW
	a.pv.crop.orig = a.pv.cropRect
	a.CropFrame(ui.Rect{X: 0, Y: 0, W: 100, H: 80}, true, true, x, 40)
	a.ApplyCrop()

	if !a.pv.cropRect.Empty() {
		t.Error("应用裁剪后选区应清空（待重新生成默认框）")
	}
	if b := a.pv.srcImg.Bounds(); b.Dx() != 90 || b.Dy() != 80 {
		t.Errorf("源图应被裁剪为 90x80, got %v", b)
	}
	crop := a.rows[0].job.Crop
	if crop == nil || crop.Min.X != 10 || crop.Min.Y != 0 || crop.Dx() != 90 || crop.Dy() != 80 {
		t.Errorf("任务应记录原始文件坐标的裁剪区, got %v", crop)
	}
	// 「调整大小」同步为裁剪后的尺寸，预设切到自定义。
	st := &a.rows[0].set
	if int(st.maxWidth) != 90 || int(st.maxHeight) != 80 || st.sizePreset != "自定义" {
		t.Errorf("裁剪后调整大小未同步: %dx%d 预设 %q",
			int(st.maxWidth), int(st.maxHeight), st.sizePreset)
	}
	// 应用后默认框重新生成为新源图的全图
	a.ensureCropBox()
	if b := a.pv.cropRect; b.Dx() != 90 || b.Dy() != 80 {
		t.Errorf("应用后应重新生成默认选区, got %v", b)
	}

	// 重置裁剪后回到「原始」预设，输入框读取原图宽高。
	a.ResetCrop()
	if st.sizePreset != "原始" || st.maxWidth != 0 || st.maxHeight != 0 {
		t.Errorf("重置后应为原始预设且不缩放: 预设 %q, %gx%g",
			st.sizePreset, st.maxWidth, st.maxHeight)
	}
	if st.srcW != 100 || st.srcH != 80 {
		t.Errorf("重置后源图尺寸应为原图 100x80, got %dx%d", st.srcW, st.srcH)
	}
	if a.rows[0].job.Crop != nil {
		t.Error("重置后任务不应保留裁剪区")
	}
}

// TestSizeDisplay 验证「原始」预设读取源图宽高，其它预设使用目标宽高。
func TestSizeDisplay(t *testing.T) {
	a := New()
	a.rows = []row{{set: defaultSettings()}}
	a.sel = 0
	st := &a.rows[0].set
	st.srcW, st.srcH = 640, 480
	if w, h := a.sizeDisplay(st); w != 640 || h != 480 {
		t.Errorf("原始预设应显示源图尺寸, got %gx%g", w, h)
	}

	st.sizePreset = "1920"
	st.maxWidth, st.maxHeight = 1920, 1080
	if w, h := a.sizeDisplay(st); w != 1920 || h != 1080 {
		t.Errorf("目标预设应显示目标尺寸, got %gx%g", w, h)
	}

	// 预览打开时以预览图（可能已裁剪）的尺寸为准。
	st.sizePreset = "原始"
	a.pv.open = true
	a.pv.idx = 0
	a.pv.srcImg = image.NewNRGBA(image.Rect(0, 0, 100, 50))
	if w, h := a.sizeDisplay(st); w != 100 || h != 50 {
		t.Errorf("预览时应使用预览图尺寸, got %gx%g", w, h)
	}
}

// TestDeleteRowFromList 验证点击行内删除不会在列表构建期间改写 rows
// （列表仍按旧行数取 Key，会越界），而是延到下一帧再移除。
func TestDeleteRowFromList(t *testing.T) {
	a := New()
	a.addPaths([]string{
		filepath.Join("C:", "1.png"),
		filepath.Join("C:", "2.png"),
		filepath.Join("C:", "3.png"),
	})
	tt := ui.NewTester(a.view, 980, 680)
	if err := tt.Click("✕"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.NumFiles() != 2 {
		t.Fatalf("点击删除后应剩 2 个文件, got %d", a.NumFiles())
	}
	if a.sel < 0 || a.sel >= a.NumFiles() {
		t.Errorf("删除后选中项应落在有效行, sel=%d", a.sel)
	}
}

// TestSettingsResponsiveColumns 验证设置区随窗口宽度切换列数：
// 窄窗口一项一行，常规宽度两项一行，宽窗口四项一行，顺序保持
// 目标格式、输出目录、调整大小、质量。
func TestSettingsResponsiveColumns(t *testing.T) {
	a := New()
	a.addPaths([]string{filepath.Join("C:", "pics", "photo.png")})
	labels := []string{"目标格式", "输出目录", "调整大小", "质量"}
	find := func(tt *ui.Tester) []ui.Rect {
		t.Helper()
		rs := make([]ui.Rect, len(labels))
		for i, s := range labels {
			r, ok := tt.Find(s)
			if !ok {
				t.Fatalf("找不到设置项 %q, texts %q", s, tt.Texts())
			}
			rs[i] = r
		}
		return rs
	}
	sameRow := func(p, q ui.Rect) bool { return p.Y <= q.Y+1 && p.Y >= q.Y-1 }

	// 同一个 Tester 调整窗口大小，避免同一 ListState 被两个列表使用。
	tt := ui.NewTester(a.view, 760, 720)

	// 窄于 800：一项一行。
	rs := find(tt)
	for i := 1; i < len(rs); i++ {
		if rs[i].Y <= rs[i-1].Y {
			t.Errorf("窄窗口应按一项一行排列: %q %v 应在 %q %v 下方",
				labels[i], rs[i], labels[i-1], rs[i-1])
		}
	}

	// 最小窗口 880：两项一行。
	tt.SetSize(880, 640)
	tt.Frame()
	rs = find(tt)
	if !sameRow(rs[0], rs[1]) || rs[0].X >= rs[1].X {
		t.Errorf("目标格式、输出目录应在同一行从左到右: %v %v", rs[0], rs[1])
	}
	if rs[2].Y <= rs[0].Y {
		t.Errorf("调整大小应换到下一行: %v", rs[2])
	}
	if !sameRow(rs[2], rs[3]) || rs[2].X >= rs[3].X {
		t.Errorf("调整大小、质量应在同一行从左到右: %v %v", rs[2], rs[3])
	}

	// 宽窗口：四项一行。
	tt.SetSize(1600, 800)
	tt.Frame()
	rs = find(tt)
	for i := 1; i < len(rs); i++ {
		if !sameRow(rs[0], rs[i]) || rs[i].X <= rs[i-1].X {
			t.Errorf("宽窗口应按四项一行排列: %q %v", labels[i], rs[i])
		}
	}

	// 不支持质量参数的格式只保留前三项。
	a.rows[0].set.targetFormat = "WEBP"
	tt.SetSize(1080, 680)
	tt.Frame()
	if tt.HasText("质量") {
		t.Errorf("WEBP 不应显示质量设置, texts %q", tt.Texts())
	}
	if !tt.HasText("调整大小") {
		t.Errorf("WEBP 应保留调整大小, texts %q", tt.Texts())
	}
}

// TestCropBoxFollowsSize 验证裁剪默认框取「调整大小」的输出尺寸，
// 未手动调整时随数值更新，手动调整后保持用户选区。
func TestCropBoxFollowsSize(t *testing.T) {
	a := New()
	a.rows = []row{{set: defaultSettings()}}
	a.sel = 0
	a.pv = preview{idx: 0, open: true, tab: 1, srcImg: image.NewNRGBA(image.Rect(0, 0, 200, 100))}
	st := &a.rows[0].set
	st.maxWidth, st.maxHeight = 160, 80

	a.ensureCropBox()
	if got, want := a.pv.cropRect, image.Rect(20, 10, 180, 90); got != want {
		t.Fatalf("默认框应取输出尺寸并居中, got %v 期望 %v", got, want)
	}
	if !a.pv.cropAuto {
		t.Fatal("生成的默认框应标记为自动")
	}

	// 改数值，默认框跟着变。
	st.maxWidth, st.maxHeight = 100, 50
	a.ensureCropBox()
	if got, want := a.pv.cropRect, image.Rect(50, 25, 150, 75); got != want {
		t.Errorf("默认框应跟随调整大小, got %v 期望 %v", got, want)
	}

	// 手动拖动后不再跟随。
	a.CropFrame(ui.Rect{W: 200, H: 100}, true, true, 100, 50)
	if a.pv.cropAuto {
		t.Fatal("手动调整后不应再是自动默认框")
	}
	prev := a.pv.cropRect
	st.maxWidth, st.maxHeight = 80, 40
	a.ensureCropBox()
	if a.pv.cropRect != prev {
		t.Errorf("手动调整后默认框不应变化, got %v 期望 %v", a.pv.cropRect, prev)
	}
}

// TestPerFileSettings 验证每个文件的转换参数互相独立：
// 裁剪只更新该文件自己的尺寸设置，点选其它行读到的是各自的参数。
func TestPerFileSettings(t *testing.T) {
	a := New()
	a.addPaths([]string{
		filepath.Join("C:", "pics", "1.png"),
		filepath.Join("C:", "pics", "2.png"),
	})
	if a.sel != 0 {
		t.Fatalf("添加后应自动选中第一个文件, sel=%d", a.sel)
	}
	a.rows[0].set.targetFormat = "PNG"
	a.rows[0].set.maxWidth = 800
	a.rows[1].set.targetFormat = "WEBP"
	a.rows[1].set.maxWidth = 400

	// 预览/裁剪第一个文件，应用裁剪只改它的参数。
	a.OpenCrop(0)
	if a.sel != 0 {
		t.Fatalf("打开裁剪应同时选中该文件, sel=%d", a.sel)
	}
	a.pv.srcImg = image.NewNRGBA(image.Rect(0, 0, 100, 80))
	a.pv.cropRect = image.Rect(10, 0, 100, 80)
	a.ApplyCrop()

	if st := &a.rows[0].set; int(st.maxWidth) != 90 || int(st.maxHeight) != 80 || st.sizePreset != "自定义" {
		t.Errorf("被裁剪文件应同步裁剪尺寸: %gx%g 预设 %q",
			st.maxWidth, st.maxHeight, st.sizePreset)
	}
	if st := &a.rows[1].set; st.maxWidth != 400 || st.sizePreset != "原始" || st.targetFormat != "WEBP" {
		t.Errorf("其它文件的参数不应被裁剪影响: %g 预设 %q 格式 %q",
			st.maxWidth, st.sizePreset, st.targetFormat)
	}

	// 点选第二个文件后，设置区读到它自己的参数。
	a.sel = 1
	st, ok := a.editSettings()
	if !ok || st != &a.rows[1].set {
		t.Fatal("选中文件后设置区应编辑该文件的参数")
	}
	if st.targetFormat != "WEBP" || st.maxWidth != 400 {
		t.Errorf("设置区读到的参数不属于第二个文件: %q %g", st.targetFormat, st.maxWidth)
	}

	// 没有选中项时设置区禁用，并回落到默认值。
	a.sel = -1
	if _, ok := a.editSettings(); ok {
		t.Error("没有选中文件时设置区应禁用")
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

// TestPreviewTabsKeepFooterHeight 验证对比页与裁剪页的底部信息栏高度
// 一致，切换标签时画布不会因下栏高度变化而跳动。
func TestPreviewTabsKeepFooterHeight(t *testing.T) {
	a := New()
	a.addPaths([]string{filepath.Join("C:", "pics", "photo.png")})
	a.pv.open = true
	a.pv.busy = true // 不启动模拟，专注布局
	a.pv.srcImg = image.NewNRGBA(image.Rect(0, 0, 400, 300))
	a.pv.srcB = ui.NewBitmap(a.pv.srcImg)

	tt := ui.NewTester(a.view, 880, 640)
	compare, ok := tt.Find("正在生成模拟结果…")
	if !ok {
		t.Fatalf("对比页缺少底部信息, texts %q", tt.Texts())
	}
	if err := tt.Click("裁剪"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	crop, ok := tt.Find("选区 400×300，输出即该尺寸")
	if !ok {
		t.Fatalf("裁剪页缺少底部信息, texts %q", tt.Texts())
	}

	cy := compare.Y + compare.H/2
	yy := crop.Y + crop.H/2
	if cy < yy-1 || cy > yy+1 {
		t.Errorf("切换标签后底部信息栏位置变化: 对比中心 %.1f, 裁剪中心 %.1f", cy, yy)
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
	// 排空回填队列：addPaths 的尺寸探测也会 dispatch，直到模拟结果落地。
	deadline := time.After(5 * time.Second)
	for a.pv.busy {
		select {
		case f := <-jobs:
			f() // 在测试 goroutine 上回填，无竞争
		case <-deadline:
			t.Fatal("等待模拟结果超时")
		}
	}
	if a.pv.err != "" {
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

// TestRemoveShowsToast 验证删除行会排队一条移除提示。
func TestRemoveShowsToast(t *testing.T) {
	a := New()
	a.rows = []row{
		{job: core.Job{SourcePath: filepath.Join("pics", "a.png")}},
		{job: core.Job{SourcePath: filepath.Join("pics", "b.png")}},
	}
	a.Remove(0)
	if len(a.toasts) != 1 {
		t.Fatalf("应排队一条提示, got %d", len(a.toasts))
	}
	if got := a.toasts[0]; got.kind != toastInfo || got.text != "已移除 a.png" {
		t.Errorf("toast = %+v, want info 已移除 a.png", got)
	}
}

// TestAddDroppedMatchesExtension 验证拖入文件按扩展名过滤，且大小写不敏感。
func TestAddDroppedMatchesExtension(t *testing.T) {
	dir := t.TempDir()
	img := filepath.Join(dir, "a.PNG")
	writeTestPNG(t, img, 2, 2)
	txt := filepath.Join(dir, "b.txt")
	if err := os.WriteFile(txt, []byte("not an image"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := New()
	a.addDropped([]string{img, txt})
	if len(a.rows) != 1 || a.rows[0].job.SourcePath != img {
		t.Fatalf("rows = %+v, want only %s", a.rows, img)
	}
}

// TestFinishToastSemantics 验证转换完成的提示按失败数选择语义。
func TestFinishToastSemantics(t *testing.T) {
	cases := []struct {
		total, failed int
		want          toastKind
	}{
		{2, 0, toastSuccess},
		{2, 1, toastWarning},
		{2, 2, toastError},
	}
	for _, c := range cases {
		a := New()
		a.running, a.total, a.failed = true, c.total, c.failed
		a.finish()
		if len(a.toasts) != 1 || a.toasts[0].kind != c.want {
			t.Errorf("total=%d failed=%d: toast = %+v, want %s", c.total, c.failed, a.toasts, c.want)
		}
	}
}

// TestToastIconsEmbedded 验证每种语义提示都取到了可绘制的图标资源。
func TestToastIconsEmbedded(t *testing.T) {
	for _, k := range []toastKind{toastInfo, toastSuccess, toastWarning, toastError} {
		if toastIcons[k] == nil {
			t.Errorf("%s 提示缺少图标", k)
		}
	}
}

// TestToastAppearsAtTop 验证轻提示显示在窗口顶部，而不是 MyGo 默认的底部。
func TestToastAppearsAtTop(t *testing.T) {
	a := New()
	tt := ui.NewTester(a.view, 900, 700)
	tt.Frame()
	a.toast("测试提示")
	tt.Frame()
	r, ok := tt.Find("测试提示")
	if !ok {
		t.Fatalf("未找到轻提示, texts %q", tt.Texts())
	}
	if r.Y+r.H > 120 {
		t.Errorf("轻提示应在窗口顶部, rect=%+v", r)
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
	// 变小用负号，变大用加号（避免出现 --25% 这样的双负号）。
	if got := savedPercentText(1250, 1000); got != "-20%" {
		t.Errorf("savedPercentText(1250,1000) = %q", got)
	}
	if got := savedPercentText(1000, 1250); got != "+25%" {
		t.Errorf("savedPercentText(1000,1250) = %q", got)
	}
}
