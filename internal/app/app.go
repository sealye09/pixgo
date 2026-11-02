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
)

// row 是文件列表的一行：任务输入 + 界面展示状态。
// 仅在主线程（view / dispatch 回调）中读写。
type row struct {
	job    core.Job
	status string // 展示文本，空串表示待转换
	failed bool
}

// App 是窗口展示的全部状态。
type App struct {
	// win 在窗口创建后设置；dispatch 把函数提交到主线程（测试中为直接执行）。
	win      *mygo.Window
	dispatch func(func())

	rows []row

	targetFormat string  // 展示名（大写），如 "JPEG"
	quality      float64 // 1-100
	sizePreset   string  // 尺寸预设名，见 sizePresets
	maxWidth     float64 // 输出最大宽（像素），0 表示不限制
	maxHeight    float64 // 输出最大高（像素），0 表示不限制
	srcW, srcH   int     // 单张源图的像素尺寸（宽高联动换算用），未知为 0
	outputDir    string

	running bool
	done    int // 已完成的任务数
	total   int
	failed  int
	message string

	pv     preview // 对比预览面板状态
	simGen int     // 预览模拟的代数，用于丢弃过期结果
	toasts []string

	listHeight float32 // 文件列表区高度（分割条位置）；0 表示默认撑满可用高度
}

// New 创建应用状态，目标格式默认 JPEG、质量 85。
func New() *App {
	a := &App{
		targetFormat: "JPEG",
		quality:      85,
		sizePreset:   "原始",
		// listHeight 留 0：首帧按可用高度撑满，用户可拖分割条调整。
	}
	a.dispatch = func(f func()) {
		if a.win != nil {
			a.win.Update(f)
			return
		}
		// 无窗口环境（测试）：直接执行。
		f()
	}
	return a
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
				a.toast(fmt.Sprintf("已添加 %d 张图片", n))
			} else {
				a.toast("所选图片均已在列表中")
			}
		})
	}()
}

// PickOutputDir 打开目录选择对话框设置输出目录。
func (a *App) PickOutputDir() {
	if a.running {
		return
	}
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:    a.win,
			Title:     "选择输出目录",
			Directory: true,
		})
		if err != nil || len(paths) == 0 {
			return
		}
		a.dispatch(func() { a.outputDir = paths[0] })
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
	a.srcW, a.srcH = 0, 0
	a.resetStats()
	a.toast("已清空列表")
}

// Remove 删除指定行。
func (a *App) Remove(i int) {
	if a.running || i < 0 || i >= len(a.rows) {
		return
	}
	a.rows = append(a.rows[:i], a.rows[i+1:]...)
	if a.pv.idx == i {
		a.pv = preview{} // 正在预览的行被移除，关闭面板
	} else if a.pv.idx > i {
		a.pv.idx-- // 保持指向同一张图
	}
	a.refreshDims()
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
	target := strings.ToLower(a.targetFormat)
	jobs := make([]core.Job, len(a.rows))
	for i := range a.rows {
		jobs[i] = core.Job{
			SourcePath:   a.rows[i].job.SourcePath,
			TargetFormat: target,
			Quality:      int(a.quality),
			MaxWidth:     int(a.maxWidth),
			MaxHeight:    int(a.maxHeight),
			Crop:         a.rows[i].job.Crop,
			OutputDir:    strings.TrimSpace(a.outputDir),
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
func (a *App) addPaths(paths []string) int {
	seen := make(map[string]bool, len(a.rows))
	for _, p := range a.rows {
		seen[p.job.SourcePath] = true
	}
	added := 0
	for _, p := range paths {
		p = filepath.Clean(p)
		if seen[p] {
			continue
		}
		seen[p] = true
		a.rows = append(a.rows, row{job: core.Job{SourcePath: p}})
		added++
	}
	if added > 0 {
		a.refreshDims()
	}
	return added
}

// refreshDims 在恰好一张图时后台读取源图像素尺寸，供宽高联动换算。
func (a *App) refreshDims() {
	if a.NumFiles() != 1 {
		a.srcW, a.srcH = 0, 0
		return
	}
	path := a.rows[0].job.SourcePath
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
			if a.NumFiles() == 1 && a.rows[0].job.SourcePath == path {
				a.srcW, a.srcH = cfg.Width, cfg.Height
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
		r.status = fmt.Sprintf("%s → %s（-%d%%）",
			humanSize(o.Res.SourceSize), humanSize(o.Res.OutputSize),
			savedPercent(o.Res.SourceSize, o.Res.OutputSize))
	}
	a.done++
}

func (a *App) finish() {
	a.running = false
	a.message = fmt.Sprintf("完成：%d 成功，%d 失败", a.total-a.failed, a.failed)
	a.toast(a.message)
}

// toast 排队一条轻提示，视图每帧取走并显示（主线程调用）。
func (a *App) toast(msg string) { a.toasts = append(a.toasts, msg) }

// takeToasts 取走全部待显示的提示。
func (a *App) takeToasts() []string {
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
		ext := strings.ToLower(filepath.Ext(p))
		if allow[ext] {
			imgs = append(imgs, p)
		}
	}
	if len(imgs) == 0 {
		a.toast("拖入的文件不是支持的图片格式")
		return
	}
	if n := a.addPaths(imgs); n > 0 {
		a.toast(fmt.Sprintf("已添加 %d 张图片", n))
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

// applySizePreset 在用户切换尺寸预设后更新输出宽高；
// 「自定义」保留输入框中的当前值。高度按源图长宽比联动。
func (a *App) applySizePreset() {
	for _, p := range sizePresets {
		if p.label == a.sizePreset && p.width >= 0 {
			a.maxWidth = float64(p.width)
			a.maxHeight = a.heightFor(a.maxWidth)
		}
	}
}

// heightFor 按源图长宽比由宽度换算等比高度；尺寸未知或宽度为 0 时返回 0。
func (a *App) heightFor(w float64) float64 {
	if a.srcW > 0 && a.srcH > 0 && w > 0 {
		return float64(int(w*float64(a.srcH)/float64(a.srcW) + 0.5))
	}
	return 0
}

// widthFor 按源图长宽比由高度换算等比宽度；尺寸未知或高度为 0 时返回 0。
func (a *App) widthFor(h float64) float64 {
	if a.srcW > 0 && a.srcH > 0 && h > 0 {
		return float64(int(h*float64(a.srcW)/float64(a.srcH) + 0.5))
	}
	return 0
}

// SizeEnabled 表示调整大小是否可用：仅单张图片时支持。
func (a *App) SizeEnabled() bool { return a.NumFiles() == 1 }

// FormatNames 返回可编码格式的展示名（大写）。
func FormatNames() []string {
	var names []string
	for _, f := range imgfmt.EncodableFormats() {
		names = append(names, strings.ToUpper(f.Name))
	}
	return names
}

// QualityVisible 表示当前目标格式是否支持质量参数。
func (a *App) QualityVisible() bool {
	f, ok := imgfmt.ByName(strings.ToLower(a.targetFormat))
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
