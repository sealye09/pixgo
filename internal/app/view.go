package app

import (
	"fmt"
	"image"
	"math"
	"path/filepath"
	"pixgo/internal/imgfmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

// View 返回可供窗口使用的界面内容。
func (a *App) View() *ui.Content { return ui.View(a.view) }

// view 构建窗口的每一帧：标题栏、工作区、转换设置与底部操作栏。
// 整体是一列：标题与操作栏按内容高度，工作区用 Grow 占满剩余高度。
func (a *App) view(c *ui.Context) {
	t := c.Theme()

	// 行内删除在列表构建期间不能立即改 rows：列表仍会按旧行数取 Key，
	// 提前缩短会越界。延迟到下一帧、列表构建之前再执行。
	if a.removeAt >= 0 {
		i := a.removeAt
		a.removeAt = -1
		a.Remove(i)
	}

	// 轻提示（后台动作经 dispatch 排队，这里取走显示）。
	for _, msg := range a.takeToasts() {
		c.Toast(msg)
	}

	root := ui.Column(c).Fill().Padding(16).Gap(12)
	// 支持把图片文件拖进窗口。
	if files := root.DroppedFiles(); len(files) > 0 {
		a.addDropped(files)
	}
	root.Children(func() {
		a.header(c, t)
		a.workArea(c, t)
		a.settings(c, t)
		a.actions(c, t)
	})
}

// workArea 是标题栏与设置之间的工作区：文件列表或内嵌预览，
// 占满剩余高度；间距由外层列的 Gap 提供。
func (a *App) workArea(c *ui.Context, t *ui.Theme) {
	ui.Column(c).Grow(1).Children(func() {
		if a.pv.open {
			a.previewInline(c)
		} else {
			a.fileArea(c, t)
		}
	})
}

// header 是标题栏：应用名、副标题与文件数徽标。
func (a *App) header(c *ui.Context, t *ui.Theme) {
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "PixGo").FontSize(20).Bold()
		ui.Text(c, "图片压缩与格式转换").TextColor(t.TextMuted)
		if n := a.NumFiles(); n > 0 {
			ui.Badge(c, fmt.Sprintf("%d 张", n)).MarginStart(ui.Auto)
		}
	})
}

// fileArea 是文件列表区；空列表时显示引导提示。
func (a *App) fileArea(c *ui.Context, t *ui.Theme) {
	if a.NumFiles() == 0 {
		ui.Column(c).Grow(1).Center().Gap(6).Children(func() {
			ui.Text(c, "尚未添加图片").FontSize(15).TextColor(t.TextMuted)
			ui.Text(c, "点击「添加图片」选择文件，或直接把图片拖进窗口").TextColor(t.TextMuted)
		})
		return
	}
	list := ui.List(
		c,
		&a.list, a.NumFiles(),
		func(i int) { a.fileRow(c, i) }).Grow(1).Gap(8)
	if list.Changed() {
		a.onSelectionChanged() // 选中别的文件时，预览跟着切换
	}
	// 被选中的行刚被删除时，列表会按 key 清空选择；这里补选相邻行，
	// 并请求下一帧按新选中重绘。
	if i := a.reselect; i >= 0 {
		a.reselect = -1
		if i < len(a.rows) {
			a.sel = i
			c.Invalidate()
		}
	}
}

// fileRow 渲染文件列表的一行：文件名与参数摘要占左侧两行，
// 转换状态贴在文件名右侧，操作按钮成组放在行尾。
func (a *App) fileRow(c *ui.Context, i int) {
	t := c.Theme()
	selected := a.sel == i
	// 选中行铺一层低透明度的强调色（混到窗口底色上），避免整行实心蓝
	// 过于抢眼；文字仍用常规颜色。
	bg := ui.Transparent
	if selected {
		bg = t.Accent.Alpha(0.15).Over(t.Background)
	}
	statusColor := t.TextMuted
	if a.RowFailed(i) {
		statusColor = t.Danger
	}

	ui.Row(c).Gap(12).AlignItems(ui.Center).PaddingX(10).PaddingY(6).
		Radius(t.Radius).Background(bg).Children(func() {
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, a.RowName(i)).Bold().Grow(1).Ellipsis("…").TextColor(t.Text)
				if s := a.RowStatus(i); s != "" {
					ui.Text(c, s).FontSize(11).TextColor(statusColor)
				}
			})
			ui.Text(c, a.RowSummary(i)).FontSize(11).TextColor(t.TextMuted)
		})
		if a.Running() {
			return // 转换中不提供行内操作
		}
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			if ui.Button(c, "预览").FontSize(12).PaddingY(5).PaddingX(9).Clicked() {
				a.OpenPreview(i)
			}
			if ui.Button(c, "裁剪").FontSize(12).PaddingY(5).PaddingX(9).Clicked() {
				a.OpenCrop(i)
			}
			if ui.Button(c, "✕").FontSize(12).PaddingY(5).PaddingX(9).Clicked() {
				a.removeAt = i
				c.Invalidate() // 下一帧开始、列表构建之前再移除
			}
		})
	})
}

// settings 是转换设置区：编辑当前选中文件的参数。
// 参数按阅读顺序排列，列数随窗口宽度切换（一项/两项/四项一行），
// 具体换行由 Flex 按每项的 basis 自动完成。
func (a *App) settings(c *ui.Context, t *ui.Theme) {
	st, enabled := a.editSettings()
	// 尺寸输入框的文本缓存按文件区分，切换选中项时不会闪出上一个文件的值。
	fileKey := ""
	if r := a.current(); r != nil {
		fileKey = r.job.SourcePath
	}

	format := func() {
		a.paramCell(c, "目标格式", func() {
			ui.Select(c, &st.targetFormat, FormatNames())
		})
	}
	quality := func() {
		a.paramCell(c, "质量", func() {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				// 滑块随窗口拉伸，保持足够长的调节行程。
				ui.StepSlider(c, &st.quality, 10, 100, 5).Grow(1)
				ui.Textf(c, "%d", int(st.quality)).Width(28).TextAlign(ui.Center)
			})
		})
	}
	maxSize := func() {
		a.paramCell(c, "调整大小", func() {
			// 原始预设显示源图像素宽高且只读；编辑输入框即转为自定义。
			w, h := a.sizeDisplay(st)
			readOnly := st.sizePreset == "原始"
			row := ui.Row(c).Gap(10).AlignItems(ui.Center)
			row.Children(func() {
				if ui.Select(c, &st.sizePreset, SizePresetNames()).Changed() {
					a.applySizePreset(st)
				}
				ui.Text(c, "宽").TextColor(t.TextMuted)
				if numberInput(c, row, sizeInputKey{"宽", fileKey}, &w, 0, 10000, readOnly) {
					st.sizePreset = "自定义"
					st.maxWidth = w
					st.maxHeight = a.heightFor(st, st.maxWidth)
				}
				ui.Text(c, "高").TextColor(t.TextMuted)
				if numberInput(c, row, sizeInputKey{"高", fileKey}, &h, 0, 10000, readOnly) {
					st.sizePreset = "自定义"
					st.maxHeight = h
					st.maxWidth = a.widthFor(st, st.maxHeight)
				}
			})
		})
	}
	outDir := func() {
		a.paramCell(c, "输出目录", func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.TextInput(c, &st.outputDir).Placeholder("默认保存到原图所在目录").Grow(1)
				if ui.Button(c, "选择").Clicked() {
					a.PickOutputDir()
				}
			})
		})
	}

	// 响应式列数：窄窗口一项一行，常规宽度两项一行，足够宽时四项一行。
	basis := float32(48)
	if w, _ := c.Size(); w < 800 {
		basis = 100
	} else if w >= 1500 {
		basis = 23
	}

	ui.Column(c).Gap(12).Disabled(!enabled).Children(func() {
		// 目标格式、输出目录、调整大小、质量依次排列，由 Flex 换行。
		ui.Row(c).Gap(24).Wrap().AlignItems(ui.Start).Children(func() {
			cell := func(build func()) {
				ui.Column(c).Grow(1).BasisPercent(basis).Children(build)
			}
			cell(format)
			cell(outDir)
			cell(maxSize)
			if a.QualityVisible(st.targetFormat) {
				cell(quality)
			}
		})

		// WebP 不显示质量滑块，补充说明其编码方式。
		if f, ok := imgfmt.ByName(strings.ToLower(st.targetFormat)); ok && f.Name == "webp" {
			ui.Text(c, "WebP 输出为无损编码，体积通常远小于 PNG").TextColor(t.TextMuted)
		}
	})
}

// paramCell 渲染一个参数：标签一行，控件在下一行。
func (a *App) paramCell(c *ui.Context, label string, control func()) {
	ui.Column(c).Gap(6).Children(func() {
		ui.Text(c, label)
		control()
	})
}

// sizeInputKey 区分不同文件、不同字段的尺寸输入框文本缓存。
type sizeInputKey struct {
	field string
	file  string
}

// numberInput 是没有步进按钮的数字输入框：编辑的文本为范围内数字时
// 立即写回 *v 并报告变化（与 NumberInput 一致），失焦后显示当前值。
// 文本状态以 key 挂在 host 元素上，随元素创建与销毁。
func numberInput(c *ui.Context, host ui.Element, key any, v *float64, lo, hi float64, disabled bool) bool {
	text := ui.Local(host, key, func() string { return strconv.FormatFloat(*v, 'f', -1, 64) })
	in := ui.TextInput(c, text).Width(84).Disabled(disabled)
	if in.Changed() {
		if x, err := strconv.ParseFloat(strings.TrimSpace(*text), 64); err == nil && x >= lo && x <= hi {
			*v = x
			return true
		}
	}
	if !in.Focused() {
		// 应用设置或联动产生的值，完整显示；未生效的输入也归位。
		*text = strconv.FormatFloat(*v, 'f', -1, 64)
	}
	return false
}

// actions 是底部操作栏：进度条在按钮行上方，之后是添加、清空、
// 状态文本、开始转换。
func (a *App) actions(c *ui.Context, t *ui.Theme) {
	ui.Column(c).Gap(12).Children(func() {
		// 进度条在按钮行上方；转换开始后一直保留，完成时停在 100%，
		// 清空列表后随统计归零而隐藏。
		if a.Running() || a.total > 0 {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Progress(c, a.Progress()).Grow(1)
				ui.Textf(c, "%d%%", int(math.Round(a.Progress()*100))).TextColor(t.TextMuted)
			})
		}
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			if ui.PrimaryButton(c, "添加图片").Clicked() {
				a.AddFiles()
			}
			if ui.Button(c, "清空").Disabled(a.Running()).Clicked() {
				a.Clear()
			}
			ui.Text(c, a.StatusText()).TextColor(a.statusColor(t))
			if a.Running() {
				ui.Spinner(c)
			}
			if ui.PrimaryButton(c, "开始转换").MarginStart(ui.Auto).Disabled(a.Running()).Clicked() {
				a.Start()
			}
		})
	})
}

// statusColor 按运行结果选择状态文本颜色。
func (a *App) statusColor(t *ui.Theme) ui.Color {
	if a.running || a.done == 0 {
		return t.TextMuted
	}
	if a.failed > 0 {
		return t.Danger
	}
	return t.Success
}

// previewInline 是内嵌在上方面板的预览视图：分「对比」与「裁剪」两页。
func (a *App) previewInline(c *ui.Context) {
	a.maybeSimulate()
	t := c.Theme()
	ui.Column(c).FillWidth().Grow(1).Gap(8).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, filepath.Base(a.previewPath())).Bold().Grow(1).Ellipsis("…")
			ui.Segmented(c, &a.pv.tab, "对比", "裁剪")
			if ui.Button(c, "关闭预览").Clicked() {
				a.pv.open = false
			}
		})
		if a.pv.tab == 1 {
			a.cropPage(c, t)
			return
		}
		a.comparePage(c, t)
	})
}

// previewFooter 是预览页底部信息栏的固定高度。对比页与裁剪页共用，
// 切换标签时画布高度不变，画面不会跳动。
const previewFooter = 32

// comparePage 是对比页：分割对比 + 统计与操作提示。
func (a *App) comparePage(c *ui.Context, t *ui.Theme) {
	a.compareBox(c, t)
	ui.Row(c).Height(previewFooter).Gap(8).AlignItems(ui.Center).Children(func() {
		switch {
		case a.pv.busy:
			ui.Spinner(c)
			ui.Text(c, "正在生成模拟结果…").TextColor(t.TextMuted)
		case a.pv.err != "":
			ui.Text(c, a.pv.err).TextColor(t.Danger)
		default:
			ui.Text(c, a.pv.stats).TextColor(t.TextMuted)
		}
	})
}

// cropPage 是裁剪页：画布在上，选区信息与操作按钮在下方（与对比页一致）。
func (a *App) cropPage(c *ui.Context, t *ui.Theme) {
	a.ensureCropBox()
	a.cropBox(c, t)
	ui.Row(c).Height(previewFooter).Gap(8).AlignItems(ui.Center).Children(func() {
		if sel := a.pv.cropRect; !sel.Empty() {
			ui.Textf(c, "选区 %d×%d，输出即该尺寸", sel.Dx(), sel.Dy()).TextColor(t.TextMuted)
		} else {
			ui.Text(c, "正在等待图片加载…").TextColor(t.TextMuted)
		}
		if ui.Button(c, "重置").FontSize(12).PaddingY(6).PaddingX(8).MarginStart(ui.Auto).Clicked() {
			a.ResetCrop()
		}
		if ui.PrimaryButton(c, "应用裁剪").FontSize(12).PaddingY(6).PaddingX(8).Disabled(!a.HasCropSelection()).Clicked() {
			a.ApplyCrop()
		}
	})
}

// splitGrab 是对比分割线的可抓取半宽（屏幕像素）。
const splitGrab = 16

// compareBox 用自绘元素实现分割对比：左=当前设置的模拟输出，右=原图，
// 可拖动分割线；角标标出两侧内容。图像按 Contain 适配（与裁剪页一致）。
func (a *App) compareBox(c *ui.Context, t *ui.Theme) {
	box := ui.Box(c).FillWidth().Grow(1).Clip().Background(t.Surface).Cursor(a.compareCursor())
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		if a.pv.srcB == nil {
			return
		}
		// 与裁剪页相同按 Contain 适配，保证两页图像显示大小一致；
		// srcImg 异常缺失时退化为整个画布。
		dr := r
		if a.pv.srcImg != nil {
			dr = imageFitRect(r, a.pv.srcImg.Bounds())
		}
		p.Image(a.pv.srcB, dr, ui.Contain)
		if a.pv.outB == nil {
			return
		}
		splitX := dr.X + dr.W*float32(a.pv.split)/100
		p.Clip(ui.Rect{X: dr.X, Y: dr.Y, W: splitX - dr.X, H: dr.H}, 0, func() {
			p.Image(a.pv.outB, dr, ui.Contain)
		})
		white := ui.RGB(255, 255, 255)
		p.Line(splitX, dr.Y, splitX, dr.Y+dr.H, 2, white)
		const handle = 9
		p.Fill(ui.Rect{X: splitX - handle, Y: dr.Y + dr.H/2 - handle, W: handle * 2, H: handle * 2}, white, handle)

		// 角标：标出两侧内容（主题的 Inverse 色可能为透明，用显式深色）。
		pill := func(x float32, s string) {
			pillText(p, ui.Rect{X: x, Y: r.Y + 8, W: pillW(s), H: 22}, s, 12, ui.RGBA(0, 0, 0, 0.7), ui.RGB(255, 255, 255))
		}
		pill(r.X+8, "转换预览")
		pill(r.X+r.W-8-pillW("原图"), "原图")
	})

	// 记录画布与指针位置供下一帧悬停光标判断；查询指针让元素持续接收移动帧。
	// PointerPosition 是元素局部坐标，Bounds 是窗口坐标，统一到窗口坐标。
	x, _, _ := box.PointerPosition()
	bx := box.Bounds()
	wx := x + bx.X
	a.pv.cmpCanvas, a.pv.cmpX = bx, wx

	// 仅在分割线附近按下才可拖动调整分割位置。
	if box.Pressed() {
		// 分割比例按图像实际绘制区域计算，忽略两侧留白。
		dr := bx
		if a.pv.srcImg != nil {
			dr = imageFitRect(bx, a.pv.srcImg.Bounds())
		}
		if dr.W > 0 {
			splitX := dr.X + dr.W*float32(a.pv.split)/100
			if !a.pv.splitDrag && math.Abs(float64(wx)-float64(splitX)) <= splitGrab {
				a.pv.splitDrag = true // 在分割线附近按下才开始拖动
			}
			if a.pv.splitDrag {
				frac := min(max((wx-dr.X)/dr.W, 0), 1)
				a.pv.split = float64(frac) * 100
			}
		}
	} else {
		a.pv.splitDrag = false
	}
}

// compareCursor 返回对比页指针处应显示的鼠标样式：悬停或拖动分割线时
// 为左右调整箭头。依据上一帧记录的画布范围与指针位置判断。
func (a *App) compareCursor() ui.Cursor {
	pv := &a.pv
	if pv.splitDrag {
		return ui.CursorResizeEW
	}
	dr := pv.cmpCanvas
	if pv.srcImg != nil {
		dr = imageFitRect(dr, pv.srcImg.Bounds())
	}
	if dr.W <= 0 {
		return ui.CursorDefault
	}
	splitX := dr.X + dr.W*float32(pv.split)/100
	if math.Abs(float64(pv.cmpX)-float64(splitX)) <= splitGrab {
		return ui.CursorResizeEW
	}
	return ui.CursorDefault
}

// cropBox 是裁剪画布：原图 Contain 适配，选区外压暗，白框 + 手柄 +
// 尺寸角标；指针交互交给 CropFrame。
func (a *App) cropBox(c *ui.Context, t *ui.Theme) {
	box := ui.Box(c).FillWidth().Grow(1).Clip().Background(t.Surface).Cursor(a.HoverCursor())
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		a.drawCrop(p, r)
	})
	// 查询指针让元素持续接收移动帧；交互状态机在 preview.go。
	x, y, over := box.PointerPosition()
	a.CropFrame(box.Bounds(), box.Pressed(), over, x, y)
}

// drawCrop 渲染裁剪画布：原图 Contain 适配，选区外压暗，
// 白色选框与可拖动手柄，右下角标出选区尺寸。
func (a *App) drawCrop(p *ui.Painter, r ui.Rect) {
	m := a.pv.srcImg
	if m == nil || a.pv.srcB == nil {
		return
	}
	b := m.Bounds()
	dr := imageFitRect(r, b)
	p.Image(a.pv.srcB, dr, ui.Contain)

	sel := a.pv.cropRect
	if sel.Empty() {
		return
	}
	vm := cropViewMap{dr: dr, b: b}
	sr := vm.selRect(sel)

	// 只在图像范围内压暗选区外的部分；图像四周的留白保持画布底色，
	// 与对比页一致。
	dim := ui.RGBA(0, 0, 0, 0.55)
	p.Fill(ui.Rect{X: dr.X, Y: dr.Y, W: dr.W, H: sr.Y - dr.Y}, dim, 0)                        // 上
	p.Fill(ui.Rect{X: dr.X, Y: sr.Y + sr.H, W: dr.W, H: dr.Y + dr.H - (sr.Y + sr.H)}, dim, 0) // 下
	p.Fill(ui.Rect{X: dr.X, Y: sr.Y, W: sr.X - dr.X, H: sr.H}, dim, 0)                        // 左
	p.Fill(ui.Rect{X: sr.X + sr.W, Y: sr.Y, W: dr.X + dr.W - (sr.X + sr.W), H: sr.H}, dim, 0) // 右

	white := ui.RGB(255, 255, 255)
	p.Stroke(sr, white, 0, 2)
	// 角与边中点的手柄，尺寸与命中判定一致（所见即可抓取）。
	for _, z := range handleZones(sr, handleCorner, handleEdge) {
		p.Fill(z.r, white, 2)
	}

	// 尺寸角标：选区右下角内侧，越界时贴画布右下角。
	label := fmt.Sprintf("%d×%d", sel.Dx(), sel.Dy())
	lw := pillW(label)
	lx := min(sr.X+sr.W-lw, r.X+r.W-lw)
	ly := min(sr.Y+sr.H-26, r.Y+r.H-26)
	pillText(p, ui.Rect{X: lx, Y: ly, W: lw, H: 22}, label, 12, ui.RGBA(0, 0, 0, 0.7), ui.RGB(255, 255, 255))
}

// imageFitRect 计算图像在对比/裁剪画布内的 Contain 绘制区域，
// 四周留出少量边距，使贴边的选区角/边手柄仍在画布内可抓取。
func imageFitRect(box ui.Rect, b image.Rectangle) ui.Rect {
	const margin = 6
	return fitContainRect(ui.Rect{
		X: box.X + margin, Y: box.Y + margin,
		W: box.W - 2*margin, H: box.H - 2*margin,
	}, b)
}

// estTextWidth 估算文本绘制宽度：CJK 等全宽字符按字号，其余按 0.6 倍。
func estTextWidth(s string, size float32) float32 {
	w := float32(0)
	for _, r := range s {
		if r > 0x2E80 {
			w += size
		} else {
			w += size * 0.6
		}
	}
	return w
}

// pillW 按文本估算角标条宽度（左右各留 10 内边距，字号 12）。
func pillW(s string) float32 { return estTextWidth(s, 12) + 20 }

// pillText 画圆角底色条并在其中绘制水平、垂直居中的文字
// （Painter.Text 以文字行框左上角定位，行高约为字号的 1.33 倍）。
func pillText(p *ui.Painter, r ui.Rect, s string, size float32, bg, fg ui.Color) {
	p.Fill(r, bg, 6)
	p.Text(r.X+(r.W-estTextWidth(s, size))/2, r.Y+(r.H-size*1.33)/2, s, size, fg)
}

// fitContainRect 计算 Contain 适配时图像在容器内的实际绘制区域。
func fitContainRect(box ui.Rect, b image.Rectangle) ui.Rect {
	iw, ih := float32(b.Dx()), float32(b.Dy())
	if iw <= 0 || ih <= 0 {
		return ui.Rect{}
	}
	s := min(box.W/iw, box.H/ih)
	w, h := iw*s, ih*s
	return ui.Rect{X: box.X + (box.W-w)/2, Y: box.Y + (box.H-h)/2, W: w, H: h}
}
