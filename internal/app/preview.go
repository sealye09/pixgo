package app

import (
	"fmt"
	"image"
	"os"
	"pixgo/internal/core"
	"pixgo/internal/imgfmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

// preview 是前后对比预览面板的状态。仅在主线程读写；
// 后台模拟的结果通过 dispatch 送回，过期的结果按代数丢弃。
type preview struct {
	idx   int     // 预览的行下标
	open  bool    // Modal 的开关（Escape/点击背景会置 false）
	split float64 // 分割位置 0-100

	busy bool
	err  string

	srcB *ui.Bitmap // 原图
	outB *ui.Bitmap // 模拟输出

	stats string // 如 "2.4 MB → 890 KB（-63%）· 1920×1080 · JPEG 质量 85"

	// 缓存：拖动质量/宽度时避免反复解码与缩放
	srcImg    image.Image
	loadedKey string      // srcImg 对应的文件路径
	srcSize   int64       // 源文件字节数
	fitImg    image.Image // 已按宽度缩放的图
	fitSrc    string      // fitImg 来自哪个文件
	fitW      int         // fitImg 对应的最大宽度

	simFmt  string // 上次模拟的格式
	simQ    int    // 上次模拟的质量
	simW    int    // 上次模拟的最大宽度
	simCrop int    // 上次模拟时的裁剪版本号

	// 裁剪
	cropMode bool            // 正在框选裁剪区域
	cropRect image.Rectangle // 框选中的区域（当前源图像素坐标）；Empty 表示未框选
	dragFrom image.Point     // 框选起点；零值表示未在拖动
	cropRev  int             // 裁剪版本号，纳入模拟键以触发重新生成
}

// simJob 是一次预览模拟的输入快照，交给后台 goroutine，主线程可继续改状态。
type simJob struct {
	gen      int
	path     string
	format   string
	quality  int
	maxWidth int

	src    image.Image // 已缓存的原图（可能为 nil）
	loaded bool        // src 有效且对应 path
	fit    image.Image // 已缓存的缩放结果（需来自同一文件）
	fitW   int
}

// simResult 是模拟的输出。
type simResult struct {
	gen        int
	err        string
	src        image.Image // 新解码的原图（nil 表示复用了缓存）
	loadedKey  string
	srcSize    int64
	fit        image.Image
	fitW       int
	out        image.Image
	outSize    int64
	outW, outH int

	format   string
	quality  int
	maxWidth int
}

// OpenPreview 打开指定行的对比预览。
func (a *App) OpenPreview(i int) {
	if a.running {
		a.toast("转换进行中，请稍后再预览")
		return
	}
	if i < 0 || i >= len(a.rows) {
		return
	}
	a.simGen++
	a.pv = preview{idx: i, open: true, split: 50}
}

// previewPath 返回当前预览的源文件路径。
func (a *App) previewPath() string {
	if a.pv.idx < 0 || a.pv.idx >= len(a.rows) {
		return ""
	}
	return a.rows[a.pv.idx].job.SourcePath
}

// maybeSimulate 在预览打开且设置变化时启动一次后台模拟。
// 由视图每帧调用；busy 期间只标记，模拟完成后下一帧自动补跑最新设置。
func (a *App) maybeSimulate() {
	pv := &a.pv
	if !pv.open || pv.busy || pv.err != "" {
		return
	}
	format := strings.ToLower(a.targetFormat)
	q, w := int(a.quality), int(a.maxWidth)
	if pv.outB != nil && pv.simFmt == format && pv.simQ == q && pv.simW == w && pv.simCrop == pv.cropRev {
		return // 已是当前设置的结果
	}
	path := a.previewPath()
	if path == "" {
		return
	}
	job := simJob{
		gen: a.simGen, path: path, format: format, quality: q, maxWidth: w,
		src: pv.srcImg, loaded: pv.loadedKey == path && pv.srcImg != nil,
		fit: pv.fitImg, fitW: pv.fitW,
	}
	if pv.fitSrc != path {
		job.fit = nil // 缩放缓存来自别的文件
	}
	pv.busy = true
	go func() {
		res := runSim(job)
		a.dispatch(func() { a.applySim(res) })
	}()
}

// runSim 在后台执行：按需解码原图 → 按需缩放 → 编码到内存 → 解码回读。
func runSim(j simJob) simResult {
	r := simResult{gen: j.gen, format: j.format, quality: j.quality, maxWidth: j.maxWidth}

	m := j.src
	if !j.loaded {
		img, err := core.DecodeFile(j.path)
		if err != nil {
			r.err = err.Error()
			return r
		}
		m = img
		r.src = img
		r.loadedKey = j.path
		if st, err := os.Stat(j.path); err == nil {
			r.srcSize = st.Size()
		}
	}

	fit := j.fit
	if j.fit == nil || j.fitW != j.maxWidth {
		fit = core.Resize(m, j.maxWidth)
		r.fit = fit
		r.fitW = j.maxWidth
	}

	out, size, err := core.SimulateFrom(fit, j.format, j.quality)
	if err != nil {
		r.err = err.Error()
		return r
	}
	b := out.Bounds()
	r.out, r.outSize = out, size
	r.outW, r.outH = b.Dx(), b.Dy()
	return r
}

// applySim 回填模拟结果；面板已关闭或已换文件时丢弃。
func (a *App) applySim(r simResult) {
	pv := &a.pv
	if r.gen != a.simGen || !pv.open {
		return
	}
	pv.busy = false
	if r.err != "" {
		pv.err = r.err
		a.toast("预览生成失败：" + truncate(r.err, 80))
		return
	}
	pv.err = ""
	if r.src != nil {
		pv.srcImg = r.src
		pv.loadedKey = r.loadedKey
		pv.srcSize = r.srcSize
		pv.srcB = ui.NewBitmap(r.src)
	}
	if r.fit != nil {
		pv.fitImg = r.fit
		pv.fitW = r.fitW
		pv.fitSrc = pv.loadedKey
	}
	pv.outB = ui.NewBitmap(r.out)
	pv.simFmt, pv.simQ, pv.simW, pv.simCrop = r.format, r.quality, r.maxWidth, pv.cropRev
	pv.stats = simStats(pv.srcSize, r)
}

// simStats 组合预览统计文本。
func simStats(srcSize int64, r simResult) string {
	pct := savedPercent(srcSize, r.outSize)
	sign := "-"
	if pct < 0 {
		sign, pct = "+", -pct
	}
	label := strings.ToUpper(r.format)
	f, ok := imgfmt.ByName(r.format)
	switch {
	case ok && f.QualitySupported:
		label = fmt.Sprintf("%s 质量 %d", label, r.quality)
	case ok:
		label += "（无损）"
	}
	return fmt.Sprintf("%s → %s（%s%d%%）· %d×%d · %s",
		humanSize(srcSize), humanSize(r.outSize), sign, pct, r.outW, r.outH, label)
}

// ToggleCrop 进入/退出裁剪模式；退出时丢弃未应用的框选。
func (a *App) ToggleCrop() {
	if a.running {
		return
	}
	pv := &a.pv
	pv.cropMode = !pv.cropMode
	pv.dragFrom = image.Point{}
	if !pv.cropMode {
		pv.cropRect = image.Rectangle{}
	}
}

// CropMode 表示是否处于裁剪框选模式。
func (a *App) CropMode() bool { return a.pv.cropMode }

// SetCropDrag 更新框选区域（源图像素坐标，自动按起点归一化）。
// from 为零值坐标时表示本次拖动的起点。
func (a *App) SetCropDrag(from, to image.Point) {
	pv := &a.pv
	pv.dragFrom = from
	pv.cropRect = rectFrom(from, to)
}

// DragSettled 在指针松开后清空拖动起点，保留已框选的区域。
func (a *App) DragSettled() {
	a.pv.dragFrom = image.Point{}
}

// ApplyCrop 应用裁剪：裁剪源图缓存、把区域换算为原始文件坐标记录到任务，
// 并递增版本号触发重新模拟。
func (a *App) ApplyCrop() {
	pv := &a.pv
	if pv.cropRect.Empty() || pv.srcImg == nil {
		return
	}
	src := pv.srcImg

	// 换算为原始文件的坐标：若此前已裁剪过，需叠加偏移。
	applied := pv.cropRect
	if i := pv.idx; i >= 0 && i < len(a.rows) && a.rows[i].job.Crop != nil {
		applied = applied.Add(a.rows[i].job.Crop.Min)
	}

	cropped := core.CropImg(src, pv.cropRect)
	pv.srcImg = cropped
	pv.srcB = ui.NewBitmap(cropped)
	pv.fitImg = nil // 缩放缓存失效
	pv.cropRect = image.Rectangle{}
	pv.cropMode = false
	pv.cropRev++

	if i := pv.idx; i >= 0 && i < len(a.rows) {
		a.rows[i].job.Crop = &applied
	}
}

// HasCropSelection 表示当前是否有可应用的框选。
func (a *App) HasCropSelection() bool { return !a.pv.cropRect.Empty() }

// rectFrom 由两点构造归一化矩形。
func rectFrom(a, b image.Point) image.Rectangle {
	return image.Rectangle{
		Min: image.Point{X: min(a.X, b.X), Y: min(a.Y, b.Y)},
		Max: image.Point{X: max(a.X, b.X), Y: max(a.Y, b.Y)},
	}
}
