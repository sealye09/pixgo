package app

import (
	"fmt"
	"image"
	"math"
	"path/filepath"
	"pixgo/internal/imgfmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

// View 返回可供窗口使用的界面内容。
func (a *App) View() *ui.Content { return ui.View(a.view) }

// view 构建窗口的每一帧：文件列表、转换设置与底部操作栏。
func (a *App) view(c *ui.Context) {
	t := c.Theme()

	// 轻提示（后台动作经 dispatch 排队，这里取走显示）。
	for _, msg := range a.takeToasts() {
		c.Toast(msg)
	}

	root := ui.Column(c).Fill().Gap(10).Padding(16)
	// 支持把图片文件拖进窗口。
	if files := root.DroppedFiles(); len(files) > 0 {
		a.addDropped(files)
	}
	root.Children(func() {
		a.header(c, t)
		a.workSplit(c, t)
		a.actions(c, t)
	})
}

// workSplit 用可拖动的分割条划分预览/文件列表（上）与转换设置（下）。
// 预览打开时上方面板切换为对比视图，下方的设置仍可交互，
// 拖动质量滑块即实时重新生成模拟结果。
func (a *App) workSplit(c *ui.Context, t *ui.Theme) {
	ui.SplitVertical(c, &a.listHeight, func() {
		if a.pv.open {
			a.previewInline(c)
			return
		}
		a.fileArea(c, t)
	}, func() {
		// 列表下方留出间隔；设置区在窗口过矮时可滚动。
		// 注意内层列不能 Fill：列高须随内容增长，滚动容器才能感知溢出。
		ui.Box(c).Height(10)
		ui.Scroll(c).Grow(1).Children(func() {
			ui.Column(c).Gap(8).Children(func() {
				a.settings(c, t)
			})
		})
	}).Fill()
}

// header 是标题栏：应用名、副标题与文件数徽标。
func (a *App) header(c *ui.Context, t *ui.Theme) {
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "PixGo").FontSize(20).Bold()
		ui.Text(c, "图片压缩与格式转换").TextColor(t.TextMuted)
		ui.Spacer(c)
		if n := a.NumFiles(); n > 0 {
			ui.Badge(c, fmt.Sprintf("%d 张", n))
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
	ui.List(c, nil, a.NumFiles(), func(i int) { a.fileRow(c, i) }).Grow(1)
}

// fileRow 渲染文件列表的一行：文件名、转换状态与操作按钮。
func (a *App) fileRow(c *ui.Context, i int) {
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, a.RowName(i)).Grow(1).Ellipsis("…")
		if s := a.RowStatus(i); s != "" {
			ui.Text(c, s).TextColor(c.Theme().TextMuted)
		}
		if a.Running() {
			return // 转换中不提供行内操作
		}
		if ui.Button(c, "预览").Clicked() {
			a.OpenPreview(i)
		}
		if ui.Button(c, "裁剪").Clicked() {
			a.OpenCrop(i)
		}
		if ui.Button(c, "✕").Clicked() {
			a.Remove(i)
		}
	})
}

// settings 是转换设置区：窗口较宽时双列排布，较窄时单列堆叠（响应式）。
func (a *App) settings(c *ui.Context, t *ui.Theme) {
	wide := false
	if w, _ := c.Size(); w >= 940 {
		wide = true
	}

	// 四个参数（cell），宽窄布局共用。
	format := func() {
		a.paramCell(c, "目标格式", func() {
			ui.Select(c, &a.targetFormat, FormatNames())
		})
	}
	quality := func() {
		if !a.QualityVisible() {
			return
		}
		a.paramCell(c, "质量", func() {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				// 滑块随窗口拉伸，保持足够长的调节行程。
				ui.StepSlider(c, &a.quality, 10, 100, 5).Grow(1)
				ui.Textf(c, "%d", int(a.quality)).Width(28).TextAlign(ui.Center)
			})
		})
	}
	maxSize := func() {
		single := a.SizeEnabled()
		a.paramCell(c, "调整大小", func() {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				if ui.Select(c, &a.sizePreset, SizePresetNames()).Changed() {
					a.applySizePreset()
				}
				ui.Text(c, "宽").TextColor(t.TextMuted)
				w := ui.NumberInput(c, &a.maxWidth, 0, 10000, 50).Width(84)
				ui.Text(c, "高").TextColor(t.TextMuted)
				h := ui.NumberInput(c, &a.maxHeight, 0, 10000, 50).Width(84)
				// 手动编辑任一维，另一维按源图长宽比联动，并切到自定义。
				if w.Changed() {
					a.sizePreset = "自定义"
					a.maxHeight = a.heightFor(a.maxWidth)
				}
				if h.Changed() {
					a.sizePreset = "自定义"
					a.maxWidth = a.widthFor(a.maxHeight)
				}
			}).Disabled(!single)
			if !single && a.NumFiles() > 1 {
				ui.Text(c, "仅单张图片支持调整大小").TextColor(t.TextMuted)
			}
		})
	}
	outDir := func() {
		a.paramCell(c, "输出目录", func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.TextInput(c, &a.outputDir).Placeholder("默认保存到原图所在目录").Grow(1)
				if ui.Button(c, "选择…").Clicked() {
					a.PickOutputDir()
				}
			})
		})
	}

	if wide {
		// 宽窗口：质量与调整大小左右排列，目标格式与输出目录一行。
		ui.Column(c).Gap(10).Children(func() {
			ui.Row(c).Gap(24).AlignItems(ui.Start).Children(func() {
				ui.Column(c).Grow(1).Children(func() { quality() })
				ui.Column(c).Grow(1).Children(func() { maxSize() })
			})
			ui.Row(c).Gap(24).AlignItems(ui.Start).Children(func() {
				ui.Column(c).Grow(1).Children(func() { format() })
				ui.Column(c).Grow(1).Children(func() { outDir() })
			})
		})
	} else {
		// 单列顺序与两列的阅读顺序一致。
		ui.Column(c).Gap(10).Children(func() {
			quality()
			maxSize()
			format()
			outDir()
		})
	}

	// WebP 不显示质量滑块，补充说明其编码方式。
	if f, ok := imgfmt.ByName(strings.ToLower(a.targetFormat)); ok && f.Name == "webp" {
		ui.Text(c, "WebP 输出为无损编码，体积通常远小于 PNG").TextColor(t.TextMuted)
	}
}

// paramCell 渲染一个参数：标签一行，控件在下一行。
func (a *App) paramCell(c *ui.Context, label string, control func()) {
	ui.Column(c).Gap(6).Children(func() {
		ui.Text(c, label)
		control()
	})
}

// actions 是底部操作栏：添加、清空、开始转换，以及进度与状态。
func (a *App) actions(c *ui.Context, t *ui.Theme) {
	ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
		if ui.PrimaryButton(c, "添加图片").Clicked() {
			a.AddFiles()
		}
		if ui.Button(c, "清空").Disabled(a.Running()).Clicked() {
			a.Clear()
		}
		ui.Spacer(c)
		if ui.PrimaryButton(c, "开始转换").Disabled(a.Running()).Clicked() {
			a.Start()
		}
	})
	if a.Running() {
		ui.Progress(c, a.Progress())
	}
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, a.StatusText()).TextColor(a.statusColor(t)).Grow(1)
		if a.Running() {
			ui.Spinner(c)
		}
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
	ui.Column(c).Fill().Gap(8).Children(func() {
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

// comparePage 是对比页：分割对比 + 统计与操作提示。
func (a *App) comparePage(c *ui.Context, t *ui.Theme) {
	a.compareBox(c, t)
	switch {
	case a.pv.busy:
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Spinner(c)
			ui.Text(c, "正在生成模拟结果…").TextColor(t.TextMuted)
		})
	case a.pv.err != "":
		ui.Text(c, a.pv.err).TextColor(t.Danger)
	default:
		ui.Text(c, a.pv.stats).TextColor(t.TextMuted)
	}
	ui.Text(c, "左半为当前设置的模拟输出，右半为原图；在图片上左右拖动对比，调整下方设置会实时重新生成").TextColor(t.TextMuted)
}

// cropPage 是裁剪页：按输出长宽比给出默认选区框，可拖动调节后应用。
func (a *App) cropPage(c *ui.Context, t *ui.Theme) {
	a.ensureCropBox()
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		if sel := a.pv.cropRect; !sel.Empty() {
			ui.Textf(c, "选区 %d×%d，输出即该尺寸", sel.Dx(), sel.Dy()).TextColor(t.TextMuted)
		} else {
			ui.Text(c, "正在等待图片加载…").TextColor(t.TextMuted)
		}
		ui.Spacer(c)
		if ui.Button(c, "重置").Clicked() {
			a.ResetCrop()
		}
		if ui.PrimaryButton(c, "应用裁剪").Disabled(!a.HasCropSelection()).Clicked() {
			a.ApplyCrop()
		}
	})
	a.cropBox(c, t)
	if a.cropAspect() > 0 {
		ui.Text(c, "拖动四角等比调整选区，上下/左右边单独调整高/宽，框内拖动调整位置").TextColor(t.TextMuted)
		return
	}
	ui.Text(c, "拖动四角或上下/左右边调整选区，框内拖动调整位置").TextColor(t.TextMuted)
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

	dim := ui.RGBA(0, 0, 0, 0.55)
	p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: sr.Y - r.Y}, dim, 0)                          // 上
	p.Fill(ui.Rect{X: r.X, Y: sr.Y + sr.H, W: r.W, H: r.Y + r.H - (sr.Y + sr.H)}, dim, 0)   // 下
	p.Fill(ui.Rect{X: r.X, Y: sr.Y, W: sr.X - r.X, H: sr.H}, dim, 0)                        // 左
	p.Fill(ui.Rect{X: sr.X + sr.W, Y: sr.Y, W: r.X + r.W - (sr.X + sr.W), H: sr.H}, dim, 0) // 右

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
