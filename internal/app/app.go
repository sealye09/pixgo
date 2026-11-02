// Package app 组装 PixGo 的界面状态与动作：文件列表、转换设置与运行进度。
// 视图（view.go）只读状态；所有变更都通过 dispatch 提交到主线程执行。
package app

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"pixgo/internal/core"
	"pixgo/internal/imgfmt"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// settings 是单个文件的转换参数；列表中的每个文件各有一份。
type settings struct {
	targetFormat string  // 展示名（大写），如 "JPEG"
	quality      float64 // 1-100
	sizePreset   string  // 尺寸预设名，见 sizePresets
	maxWidth     float64 // 输出最大宽（像素），0 表示不限制
	maxHeight    float64 // 输出最大高（像素），0 表示不限制
	outputDir    string
	srcW, srcH   int // 该文件当前工作图的像素尺寸（宽高联动用），未知为 0
}

// defaultSettings 返回新文件的默认转换参数。
func defaultSettings() settings {
	return settings{targetFormat: "JPEG", quality: 85, sizePreset: "原始"}
}

// row 是文件列表的一行：任务输入 + 独立的转换参数 + 界面展示状态。
// 仅在主线程（view / dispatch 回调）中读写。
type row struct {
	job    core.Job
	set    settings
	status string // 展示文本，空串表示待转换
	failed bool
}

// toastKind 是轻提示的语义类型，决定提示点的颜色与读屏语义。
type toastKind string

const (
	toastInfo    toastKind = "info"
	toastSuccess toastKind = "success"
	toastWarning toastKind = "warning"
	toastError   toastKind = "error"
)

// toastMsg 是一条待显示的轻提示。
type toastMsg struct {
	text string
	kind toastKind
}

// App 是窗口展示的全部状态。
type App struct {
	// win 在窗口创建后设置；dispatch 把函数提交到主线程（测试中为直接执行）。
	win      *mygo.Window
	dispatch func(func())

	rows     []row
	sel      int          // 当前选中的文件行，-1 表示未选中
	list     ui.ListState // 文件列表的选中状态
	removeAt int          // 待删除的行（构建列表期间不能直接改 rows），-1 表示无
	reselect int          // 删除选中行后要改选的行，待列表同步后生效，-1 表示无

	defaults settings // 没有选中文件时设置区显示的值

	running bool
	done    int // 已完成的任务数
	total   int
	failed  int
	message string

	pv     preview // 对比预览面板状态
	simGen int     // 预览模拟的代数，用于丢弃过期结果
	toasts []toastMsg
}

// New 创建应用状态；新文件的转换参数由 defaultSettings 提供。
func New() *App {
	a := &App{
		sel:      -1,
		removeAt: -1,
		reselect: -1,
		defaults: defaultSettings(),
	}
	a.dispatch = func(f func()) {
		if a.win != nil {
			a.win.Update(f)
			return
		}
		// 无窗口环境（测试）：直接执行。
		f()
	}
	// 列表按文件路径记住选中项，增删其它行时不会错位。
	a.list.Selected = &a.sel
	a.list.Key = func(i int) any { return a.rows[i].job.SourcePath }
	return a
}

// current 返回当前选中的文件；没有选中时返回 nil。
func (a *App) current() *row {
	if a.sel >= 0 && a.sel < len(a.rows) {
		return &a.rows[a.sel]
	}
	return nil
}

// editSettings 返回设置区正在编辑的参数；没有选中文件时用默认值并禁用。
func (a *App) editSettings() (*settings, bool) {
	if r := a.current(); r != nil {
		return &r.set, true
	}
	return &a.defaults, false
}

// onSelectionChanged 在用户点选文件后同步预览：预览打开时切到新文件，
// 并保持当前的对比/裁剪标签页。
func (a *App) onSelectionChanged() {
	if a.sel < 0 || a.sel >= len(a.rows) {
		return
	}
	if a.pv.open {
		tab := a.pv.tab
		a.OpenPreview(a.sel)
		a.pv.tab = tab
	}
}

// SetWindow 绑定窗口句柄，对话框与状态更新都通过它。
func (a *App) SetWindow(w *mygo.Window) { a.win = w }

// AddFiles 打开多选文件对话框，选中的图片加入列表（去重）。
func (a *App) AddFiles() {
	if a.running {
		return
	}
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:   a.win,
			Title:    "选择图片",
			Multiple: true,
			Filters:  []mygo.FileFilter{{Name: "图片", Extensions: decodableExts()}},
		})
		if err != nil || len(paths) == 0 {
			return // 用户取消
		}
		a.dispatch(func() {
			if n := a.addPaths(paths); n > 0 {
				a.notify(toastSuccess, fmt.Sprintf("已添加 %d 张图片", n))
			} else {
				a.notify(toastWarning, "所选图片均已在列表中")
			}
		})
	}()
}

// PickOutputDir 打开目录选择对话框，设置当前选中文件的输出目录。
func (a *App) PickOutputDir() {
	if a.running {
		return
	}
	r := a.current()
	if r == nil {
		return
	}
	path := r.job.SourcePath
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:    a.win,
			Title:     "选择输出目录",
			Directory: true,
		})
		if err != nil || len(paths) == 0 {
			return
		}
		a.dispatch(func() {
			if cur := a.current(); cur != nil && cur.job.SourcePath == path {
				cur.set.outputDir = paths[0]
			}
		})
	}()
}

// Clear 清空文件列表；转换进行中不可操作。
func (a *App) Clear() {
	if a.running {
		return
	}
	if len(a.rows) == 0 {
		return
	}
	a.rows = nil
	a.pv = preview{}
	a.sel = -1
	a.removeAt = -1
	a.reselect = -1
	a.resetStats()
	a.notify(toastInfo, "已清空列表")
}

// Remove 删除指定行，并维护选中项与预览下标。
func (a *App) Remove(i int) {
	if a.running || i < 0 || i >= len(a.rows) {
		return
	}
	name := filepath.Base(a.rows[i].job.SourcePath)
	a.rows = append(a.rows[:i], a.rows[i+1:]...)
	a.notify(toastInfo, "已移除 "+name)
	if a.pv.idx == i {
		a.pv = preview{} // 正在预览的行被移除，关闭面板
	} else if a.pv.idx > i {
		a.pv.idx-- // 保持指向同一张图
	}
	switch {
	case a.sel == i:
		// 移除的是选中行，改选相邻行。列表会按 key 丢掉已删除的选择，
		// 所以要等它同步完再写回选中项。
		a.sel = -1
		if len(a.rows) > 0 {
			a.reselect = min(i, len(a.rows)-1)
		}
	case a.sel > i:
		a.sel--
	}
}

// Start 以当前设置对所有文件发起转换，异步执行并汇报进度。
func (a *App) Start() {
	if a.running {
		return
	}
	if len(a.rows) == 0 {
		a.message = "请先添加图片"
		return
	}
	jobs := make([]core.Job, len(a.rows))
	for i := range a.rows {
		st := &a.rows[i].set
		jobs[i] = core.Job{
			SourcePath:   a.rows[i].job.SourcePath,
			TargetFormat: strings.ToLower(st.targetFormat),
			Quality:      int(st.quality),
			MaxWidth:     int(st.maxWidth),
			MaxHeight:    int(st.maxHeight),
			Crop:         a.rows[i].job.Crop,
			OutputDir:    strings.TrimSpace(st.outputDir),
		}
		a.rows[i].status = ""
		a.rows[i].failed = false
	}
	a.running, a.done, a.total, a.failed = true, 0, len(jobs), 0
	a.message = ""

	go func() {
		core.Run(jobs, core.DefaultWorkers(), func(o core.Outcome) {
			a.dispatch(func() { a.apply(o) })
		})
		a.dispatch(a.finish)
	}()
}

// --- 以下方法仅在主线程调用 ---

// addPaths 把文件加入列表（去重），返回新添加的数量。
// 新文件沿用当前选中文件的转换参数，然后各自独立修改。
func (a *App) addPaths(paths []string) int {
	seen := make(map[string]bool, len(a.rows))
	for _, p := range a.rows {
		seen[p.job.SourcePath] = true
	}
	base := a.defaults
	if r := a.current(); r != nil {
		base = r.set
	}
	first := len(a.rows)
	added := 0
	for _, p := range paths {
		p = filepath.Clean(p)
		if seen[p] {
			continue
		}
		seen[p] = true
		st := base
		st.srcW, st.srcH = 0, 0 // 尺寸按各自的文件读取
		a.rows = append(a.rows, row{job: core.Job{SourcePath: p}, set: st})
		added++
	}
	if added > 0 {
		if a.sel < 0 {
			a.sel = first // 没有选中项时选中第一个新文件
		}
		for i := first; i < len(a.rows); i++ {
			a.loadDims(a.rows[i].job.SourcePath)
		}
	}
	return added
}

// loadDims 后台读取源图像素尺寸，供该文件的宽高联动与「原始」显示。
// 结果按路径匹配回填，行被删除或移动时不会错位。
func (a *App) loadDims(path string) {
	go func() {
		f, err := os.Open(path)
		if err != nil {
			return
		}
		defer func() { _ = f.Close() }()
		cfg, _, err := image.DecodeConfig(f)
		if err != nil {
			return
		}
		a.dispatch(func() {
			for i := range a.rows {
				r := &a.rows[i]
				if r.job.SourcePath == path && r.job.Crop == nil {
					r.set.srcW, r.set.srcH = cfg.Width, cfg.Height
				}
			}
		})
	}()
}

func (a *App) apply(o core.Outcome) {
	if o.Index < 0 || o.Index >= len(a.rows) {
		return
	}
	r := &a.rows[o.Index]
	if o.Err != "" {
		r.failed = true
		r.status = "失败：" + truncate(o.Err, 64)
		a.failed++
	} else {
		r.failed = false
		r.status = fmt.Sprintf("%s → %s（%s）",
			humanSize(o.Res.SourceSize), humanSize(o.Res.OutputSize),
			savedPercentText(o.Res.SourceSize, o.Res.OutputSize))
	}
	a.done++
}

func (a *App) finish() {
	a.running = false
	a.message = fmt.Sprintf("完成：%d 成功，%d 失败", a.total-a.failed, a.failed)
	switch a.failed {
	case 0:
		a.notify(toastSuccess, a.message)
	case a.total:
		a.notify(toastError, a.message)
	default:
		a.notify(toastWarning, a.message)
	}
}

// toast 排队一条普通（信息）提示；带语义的提示用 notify。
func (a *App) toast(msg string) { a.notify(toastInfo, msg) }

// notify 排队一条带语义的轻提示，视图每帧取走并显示（主线程调用）。
func (a *App) notify(kind toastKind, msg string) {
	a.toasts = append(a.toasts, toastMsg{text: msg, kind: kind})
}

// takeToasts 取走全部待显示的提示。
func (a *App) takeToasts() []toastMsg {
	if len(a.toasts) == 0 {
		return nil
	}
	msgs := a.toasts
	a.toasts = nil
	return msgs
}

// addDropped 把拖入窗口的文件加入列表，忽略非图片格式。
func (a *App) addDropped(paths []string) {
	allow := make(map[string]bool)
	for _, ext := range decodableExts() {
		allow[ext] = true
	}
	var imgs []string
	for _, p := range paths {
		// decodableExts 返回不带点的扩展名，而 filepath.Ext 带点，去掉再比较。
		ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(p)), ".")
		if allow[ext] {
			imgs = append(imgs, p)
		}
	}
	if len(imgs) == 0 {
		a.notify(toastError, "拖入的文件不是支持的图片格式")
		return
	}
	if n := a.addPaths(imgs); n > 0 {
		a.notify(toastSuccess, fmt.Sprintf("已添加 %d 张图片", n))
	}
}

func (a *App) resetStats() {
	a.done, a.total, a.failed = 0, 0, 0
	a.message = ""
}

// --- 以下为只读辅助，供视图使用 ---

// sizePresets 是「调整大小」的常用预设；width 为 -1 表示自定义输入。
var sizePresets = []struct {
	label string
	width int
}{
	{"原始", 0},
	{"1920", 1920},
	{"1280", 1280},
	{"1024", 1024},
	{"800", 800},
	{"自定义", -1},
}

// SizePresetNames 返回尺寸预设的展示名。
func SizePresetNames() []string {
	names := make([]string, 0, len(sizePresets))
	for _, p := range sizePresets {
		names = append(names, p.label)
	}
	return names
}

// previewSettings 返回正在预览的文件的参数；没有有效预览时返回默认值。
func (a *App) previewSettings() *settings {
	if a.pv.idx >= 0 && a.pv.idx < len(a.rows) {
		return &a.rows[a.pv.idx].set
	}
	return &a.defaults
}

// workingSize 返回参数 st 对应文件的工作图尺寸：它正在预览时用预览图
// （可能已裁剪）的尺寸，否则用该文件记录的源图尺寸。
func (a *App) workingSize(st *settings) (int, int) {
	if a.pv.open && a.pv.srcImg != nil && a.sel >= 0 && a.sel < len(a.rows) &&
		a.sel == a.pv.idx && st == &a.rows[a.sel].set {
		b := a.pv.srcImg.Bounds()
		return b.Dx(), b.Dy()
	}
	return st.srcW, st.srcH
}

// sizeDisplay 返回「调整大小」输入框应显示的宽高。
// 「原始」读取源图像素尺寸，而不是内部的 0（0 表示不缩放）。
func (a *App) sizeDisplay(st *settings) (float64, float64) {
	if st.sizePreset == "原始" {
		w, h := a.workingSize(st)
		return float64(w), float64(h)
	}
	return st.maxWidth, st.maxHeight
}

// applySizePreset 在用户切换尺寸预设后更新输出宽高；
// 「自定义」以源图尺寸为起点，高度按源图长宽比联动。
func (a *App) applySizePreset(st *settings) {
	if st.sizePreset == "自定义" {
		if sw, sh := a.workingSize(st); sw > 0 && sh > 0 {
			st.maxWidth, st.maxHeight = float64(sw), float64(sh)
		}
		return
	}
	for _, p := range sizePresets {
		if p.label == st.sizePreset && p.width >= 0 {
			st.maxWidth = float64(p.width)
			st.maxHeight = a.heightFor(st, st.maxWidth)
			return
		}
	}
}

// heightFor 按源图长宽比由宽度换算等比高度；尺寸未知或宽度为 0 时返回 0。
func (a *App) heightFor(st *settings, w float64) float64 {
	sw, sh := a.workingSize(st)
	if sw > 0 && sh > 0 && w > 0 {
		return float64(int(w*float64(sh)/float64(sw) + 0.5))
	}
	return 0
}

// widthFor 按源图长宽比由高度换算等比宽度；尺寸未知或高度为 0 时返回 0。
func (a *App) widthFor(st *settings, h float64) float64 {
	sw, sh := a.workingSize(st)
	if sw > 0 && sh > 0 && h > 0 {
		return float64(int(h*float64(sw)/float64(sh) + 0.5))
	}
	return 0
}

// FormatNames 返回可编码格式的展示名（大写）。
func FormatNames() []string {
	var names []string
	for _, f := range imgfmt.EncodableFormats() {
		names = append(names, strings.ToUpper(f.Name))
	}
	return names
}

// QualityVisible 表示目标格式 format 是否支持质量参数。
func (a *App) QualityVisible(format string) bool {
	f, ok := imgfmt.ByName(strings.ToLower(format))
	return ok && f.QualitySupported
}

// NumFiles 返回列表中的文件数。
func (a *App) NumFiles() int { return len(a.rows) }

// Running 表示转换是否进行中。
func (a *App) Running() bool { return a.running }

// Progress 返回 0-1 的完成进度。
func (a *App) Progress() float64 {
	if a.total == 0 {
		return 0
	}
	return float64(a.done) / float64(a.total)
}

// StatusText 是底部状态栏文本。
func (a *App) StatusText() string {
	switch {
	case a.running:
		return fmt.Sprintf("转换中 %d/%d", a.done, a.total)
	case a.message != "":
		return a.message
	default:
		return "就绪"
	}
}

// RowStatus 返回第 i 行的展示状态文本（空串表示待转换）。
func (a *App) RowStatus(i int) string {
	if i < 0 || i >= len(a.rows) {
		return ""
	}
	return a.rows[i].status
}

// RowFailed 表示第 i 行是否转换失败。
func (a *App) RowFailed(i int) bool {
	if i < 0 || i >= len(a.rows) {
		return false
	}
	return a.rows[i].failed
}

// RowName 返回第 i 行展示的文件名。
func (a *App) RowName(i int) string {
	if i < 0 || i >= len(a.rows) {
		return ""
	}
	return filepath.Base(a.rows[i].job.SourcePath)
}

// RowSummary 返回第 i 行的参数摘要：目标格式、质量、输出尺寸与裁剪状态。
func (a *App) RowSummary(i int) string {
	if i < 0 || i >= len(a.rows) {
		return ""
	}
	r := &a.rows[i]
	st := &r.set
	parts := []string{st.targetFormat}
	if a.QualityVisible(st.targetFormat) {
		parts = append(parts, fmt.Sprintf("质量 %d", int(st.quality)))
	}
	switch {
	case st.sizePreset == "原始":
		if st.srcW > 0 && st.srcH > 0 {
			parts = append(parts, fmt.Sprintf("原图 %d×%d", st.srcW, st.srcH))
		} else {
			parts = append(parts, "原始尺寸")
		}
	case st.maxWidth > 0 && st.maxHeight > 0:
		parts = append(parts, fmt.Sprintf("%d×%d", int(st.maxWidth), int(st.maxHeight)))
	}
	if r.job.Crop != nil {
		parts = append(parts, "已裁剪")
	}
	return strings.Join(parts, " · ")
}
