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
	idx       int     // 预览的行下标
	open      bool    // 面板是否打开
	tab       int     // 0 对比预览，1 裁剪
	split     float64 // 分割位置 0-100
	splitDrag bool    // 是否正在拖动对比分割线

	busy bool
	err  string

	srcB *ui.Bitmap // 原图
	outB *ui.Bitmap // 模拟输出

	stats string // 如 "2.4 MB → 890 KB（-63%）· 1920×1080 · JPEG 质量 85"

	// 缓存：拖动质量/宽度时避免反复解码与缩放
	srcImg    image.Image
	loadedKey string      // srcImg 对应的文件路径
	srcSize   int64       // 源文件字节数
	fitImg    image.Image // 已按尺寸约束缩放的图
	fitSrc    string      // fitImg 来自哪个文件
	fitW      int         // fitImg 对应的最大宽度
	fitH      int         // fitImg 对应的最大高度

	simFmt  string // 上次模拟的格式
	simQ    int    // 上次模拟的质量
	simW    int    // 上次模拟的最大宽度
	simH    int    // 上次模拟的最大高度
	simCrop int    // 上次模拟时的裁剪版本号

	// 裁剪
	cropRect  image.Rectangle // 选区（当前源图像素坐标）；Empty 表示待生成默认框
	cropAuto  bool            // 选区仍是默认框，随「调整大小」数值更新
	crop      cropDrag        // 拖动状态
	cropRev   int             // 裁剪版本号，纳入模拟键以触发重新生成
	canvas    ui.Rect         // 上一帧裁剪画布的范围（悬停手柄检测用）
	px, py    float32         // 上一帧指针在画布内的位置
	cmpCanvas ui.Rect         // 上一帧对比画布的范围（分割线悬停检测用）
	cmpX      float32         // 上一帧指针在对比画布内的位置
}

// simJob 是一次预览模拟的输入快照，交给后台 goroutine，主线程可继续改状态。
type simJob struct {
	gen       int
	path      string
	format    string
	quality   int
	maxWidth  int
	maxHeight int

	src    image.Image // 已缓存的原图（可能为 nil）
	loaded bool        // src 有效且对应 path
	fit    image.Image // 已缓存的缩放结果（需来自同一文件）
	fitW   int
	fitH   int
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
	fitH       int
	out        image.Image
	outSize    int64
	outW, outH int

	format    string
	quality   int
	maxWidth  int
	maxHeight int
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
	a.sel = i // 预览即选中该文件，设置区随之切换
	a.pv = preview{idx: i, open: true, split: 50}
}

// OpenCrop 打开指定行的裁剪视图（与对比预览共用面板，切到裁剪页）。
func (a *App) OpenCrop(i int) {
	a.OpenPreview(i)
	if a.pv.open {
		a.pv.tab = 1
	}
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
	if !pv.open || pv.busy || pv.err != "" || pv.crop.mode != cropNone {
		return // 拖动裁剪框时不重新生成
	}
	st := a.previewSettings()
	format := strings.ToLower(st.targetFormat)
	q, w, h := int(st.quality), int(st.maxWidth), int(st.maxHeight)
	if pv.outB != nil && pv.simFmt == format && pv.simQ == q && pv.simW == w &&
		pv.simH == h && pv.simCrop == pv.cropRev {
		return // 已是当前设置的结果
	}
	path := a.previewPath()
	if path == "" {
		return
	}
	job := simJob{
		gen: a.simGen, path: path, format: format, quality: q, maxWidth: w, maxHeight: h,
		src: pv.srcImg, loaded: pv.loadedKey == path && pv.srcImg != nil,
		fit: pv.fitImg, fitW: pv.fitW, fitH: pv.fitH,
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
	r := simResult{gen: j.gen, format: j.format, quality: j.quality, maxWidth: j.maxWidth, maxHeight: j.maxHeight}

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
	if j.fit == nil || j.fitW != j.maxWidth || j.fitH != j.maxHeight {
		fit = core.Resize(m, j.maxWidth, j.maxHeight)
		r.fit = fit
		r.fitW, r.fitH = j.maxWidth, j.maxHeight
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
		pv.fitW, pv.fitH = r.fitW, r.fitH
		pv.fitSrc = pv.loadedKey
	}
	pv.outB = ui.NewBitmap(r.out)
	pv.simFmt, pv.simQ, pv.simW, pv.simH, pv.simCrop = r.format, r.quality, r.maxWidth, r.maxHeight, pv.cropRev
	pv.stats = simStats(pv.srcSize, r)
}

// simStats 组合预览统计文本。
func simStats(srcSize int64, r simResult) string {
	label := strings.ToUpper(r.format)
	f, ok := imgfmt.ByName(r.format)
	switch {
	case ok && f.QualitySupported:
		label = fmt.Sprintf("%s 质量 %d", label, r.quality)
	case ok:
		label += "（无损）"
	}
	return fmt.Sprintf("%s → %s（%s）· %d×%d · %s",
		humanSize(srcSize), humanSize(r.outSize), savedPercentText(srcSize, r.outSize),
		r.outW, r.outH, label)
}

// --- 裁剪 ---

// cropAspect 返回四角等比缩放锁定的长宽比（宽/高）：
// 输出宽高均已设置时按输出比例，否则按源图比例（原始尺寸）；
// 图像未加载时返回 0。
func (a *App) cropAspect() float64 {
	st := a.previewSettings()
	if st.maxWidth > 0 && st.maxHeight > 0 {
		return st.maxWidth / st.maxHeight
	}
	if img := a.pv.srcImg; img != nil {
		if b := img.Bounds(); b.Dx() > 0 && b.Dy() > 0 {
			return float64(b.Dx()) / float64(b.Dy())
		}
	}
	return 0
}

// ensureCropBox 保证裁剪页有选区：首次进入（或应用裁剪后）时按
// 「调整大小」的输出宽高生成居中的默认框。默认框未手动调整过时
// 随数值实时更新；用户拖动过选区后保持其选择。由裁剪页每帧调用。
func (a *App) ensureCropBox() {
	pv := &a.pv
	if pv.tab != 1 || pv.srcImg == nil || pv.crop.mode != cropNone {
		return
	}
	st := a.previewSettings()
	if pv.cropRect.Empty() || pv.cropAuto {
		pv.cropRect = defaultCropRect(pv.srcImg.Bounds(), int(st.maxWidth), int(st.maxHeight))
		pv.cropAuto = true
	}
}

// ResetCrop 撤销对该图已应用的裁剪，回到最初状态：重新加载原图、
// 清除任务上的裁剪记录，选区清空待按输出比例重新生成默认框。
// 重置是低频操作，直接同步解码原图。
func (a *App) ResetCrop() {
	i := a.pv.idx
	if i < 0 || i >= len(a.rows) {
		return
	}
	img, err := core.DecodeFile(a.rows[i].job.SourcePath)
	if err != nil {
		a.toast("重置失败：" + truncate(err.Error(), 80))
		return
	}
	r := &a.rows[i]
	hadCrop := r.job.Crop != nil
	r.job.Crop = nil
	a.pv.srcImg = img
	a.pv.srcB = ui.NewBitmap(img)
	a.pv.fitImg = nil // 缩放缓存失效
	a.pv.cropRect = image.Rectangle{}
	a.pv.crop.mode = cropNone
	a.pv.cropRev++
	b := img.Bounds()
	r.set.srcW, r.set.srcH = b.Dx(), b.Dy()
	// 撤销裁剪后，该文件回到「原始」预设，输入框读取原图宽高。
	// 仅在有裁剪时改动，避免未裁剪时的重置操作覆盖用户设置。
	if hadCrop {
		r.set.maxWidth, r.set.maxHeight = 0, 0
		r.set.sizePreset = "原始"
	}
}

// CropFrame 处理裁剪画布的每帧指针输入（画布内屏幕坐标，over 表示
// 指针是否在画布内）。按下时按命中部位开始移动/缩放，框外按下取
// 最近的角/边调整选区；拖动中指针短暂离开画布不中断，回到画布内
// 且未按下时结束。锁定输出长宽比时缩放按比例进行。
func (a *App) CropFrame(bounds ui.Rect, pressed, over bool, x, y float32) {
	m := a.pv.srcImg
	if m == nil {
		return
	}
	pv := &a.pv
	// PointerPosition 是元素局部坐标，Bounds 是窗口坐标；命中判定、
	// 像素映射与绘制都用窗口坐标，这里先把指针换算过去。
	wx, wy := x+bounds.X, y+bounds.Y
	a.pv.canvas, a.pv.px, a.pv.py = bounds, wx, wy
	if pv.crop.mode == cropNone {
		if !pressed {
			return
		}
	} else if over && !pressed {
		// 按下状态无法在画布外跟踪，回到画布内仍未按下即结束拖动。
		pv.crop.mode = cropNone
		return
	}
	vm := cropViewMap{dr: imageFitRect(bounds, m.Bounds()), b: m.Bounds()}
	if vm.dr.W <= 0 || vm.dr.H <= 0 {
		return
	}

	pt := vm.toPix(wx, wy)
	sel := vm.selRect(pv.cropRect)
	aspect := a.cropAspect()
	if pv.crop.mode == cropNone {
		h := hitHandle(sel, wx, wy)
		if h == cropDraw {
			// 框外按下不重新框选，改为拖动最近的角/边调整选区。
			h = nearestHandle(sel, wx, wy)
		}
		pv.crop.mode = h
		pv.crop.orig = pv.cropRect
		pv.crop.anchor = pt
		pv.cropAuto = false // 手动调整后不再跟随「调整大小」
		return
	}

	switch pv.crop.mode {
	case cropMove:
		pv.cropRect = movedCrop(pv.crop.orig, pv.crop.anchor, pt, m.Bounds())
	default:
		if aspect > 0 {
			pv.cropRect = resizeCropLocked(pv.crop.orig, pv.crop.mode, pt, m.Bounds(), aspect)
		} else {
			pv.cropRect = resizeCrop(pv.crop.orig, pv.crop.mode, pt, m.Bounds())
		}
	}
}

// HoverCursor 返回裁剪画布当前指针处应显示的鼠标样式。
// 依据上一帧记录的画布范围与指针位置命中交互部位；拖动中固定为该部位。
func (a *App) HoverCursor() ui.Cursor {
	pv := &a.pv
	if pv.crop.mode != cropNone {
		if pv.crop.mode == cropMove {
			return ui.CursorGrabbing
		}
		return pv.crop.mode.cursor()
	}
	if pv.srcImg == nil {
		return ui.CursorCrosshair
	}
	vm := cropViewMap{dr: imageFitRect(pv.canvas, pv.srcImg.Bounds()), b: pv.srcImg.Bounds()}
	sel := vm.selRect(pv.cropRect)
	h := hitHandle(sel, pv.px, pv.py)
	if h == cropDraw {
		// 框外与拖动行为一致，按最近角/边显示调整光标。
		h = nearestHandle(sel, pv.px, pv.py)
	}
	return h.cursor()
}

// ApplyCrop 应用裁剪：裁剪源图缓存、把区域换算为原始文件坐标记录到任务，
// 并递增版本号触发重新模拟。应用后裁剪页重新生成默认框。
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
	pv.crop.mode = cropNone
	pv.cropRev++

	// 裁剪只影响当前文件：记录裁剪区，并让它自己的「调整大小」与
	// 裁剪结果同步，宽高取裁剪后的像素尺寸，预设切到自定义。
	b := cropped.Bounds()
	if i := pv.idx; i >= 0 && i < len(a.rows) {
		r := &a.rows[i]
		r.job.Crop = &applied
		r.set.srcW, r.set.srcH = b.Dx(), b.Dy()
		r.set.maxWidth, r.set.maxHeight = float64(b.Dx()), float64(b.Dy())
		r.set.sizePreset = "自定义"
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
