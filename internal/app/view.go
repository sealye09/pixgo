package app

import (
	"fmt"
	"image"
	"math"
	"path/filepath"
	"pixgo/internal/app/theme"
	appui "pixgo/internal/app/ui"

	"github.com/egoist/mygo/ui"
)

// View 返回可供窗口使用的界面内容。
func (a *App) View() *ui.Content { return ui.View(a.view) }

// view 构建窗口的每一帧：标题栏、工作区、转换设置与底部操作栏。
// 整体是一列：标题与操作栏按内容高度，工作区用 Grow 占满剩余高度。
func (a *App) view(c *ui.Context) {
	th := theme.From(c.Theme())

	// 行内删除在列表构建期间不能立即改 rows：列表仍会按旧行数取 Key，
	// 提前缩短会越界。延迟到下一帧、列表构建之前再执行。
	if a.removeAt >= 0 {
		i := a.removeAt
		a.removeAt = -1
		a.Remove(i)
	}

	// 轻提示（后台动作经 dispatch 排队，这里取走显示）。
	for _, m := range a.takeToasts() {
		c.AddToast(ui.Toast{ID: m.text, Title: m.text, Type: string(m.kind)})
	}

	root := ui.Column(c).Fill().Padding(theme.Space4).Gap(theme.Space3)
	// 支持把图片文件拖进窗口。
	if files := root.DroppedFiles(); len(files) > 0 {
		a.addDropped(files)
	}
	root.Children(func() {
		a.header(c)
		a.workArea(c, th)
		a.settings(c, th)
		a.actions(c, th)
	})
	a.toastLayer(c, th)
}

// toastLayer 在窗口顶部居中显示轻提示。MyGo 默认把 toast 放在底部并用反色，
// 这里改用 shadcn 语义主题的 popover 表面，明暗模式下都与页面协调。
func (a *App) toastLayer(c *ui.Context, th theme.Theme) {
	raw := c.Theme()
	ui.ToastViewportBase(c, func(viewport ui.Element, toasts []ui.Toast) {
		viewport.Top(theme.Space4).Justify(ui.Start).AlignItems(ui.Center).Gap(theme.Space2)
		for _, ts := range toasts {
			// shadcn 只有 destructive 角色；成功/警告用 MyGo 主题的原始颜色。
			tone := th.Primary
			switch toastKind(ts.Type) {
			case toastSuccess:
				tone = raw.Success
			case toastWarning:
				tone = raw.Warning
			case toastError:
				tone = th.Destructive
			}
			icon := toastIcons[toastKind(ts.Type)]
			if icon == nil {
				icon = toastIcons[toastInfo]
			}
			p := ui.ToastBase(c, ts)
			box := p.Root.Row().AlignItems(ui.Center).Gap(theme.Space2).
				PaddingY(theme.Space2).PaddingX(theme.Space3).
				Radius(th.Radius).Background(th.Popover).
				Border(theme.SpacePx, th.Border).
				TextColor(th.PopoverForeground).MaxWidthPercent(80).
				Shadow(0, theme.Space1p5, theme.Space5, 0, theme.Black.Alpha(theme.Opacity20))
			box.Children(func() {
				ui.Icon(c, icon).Width(theme.Space4).Height(theme.Space4).TextColor(tone)
				ui.Text(c, ts.Title)
			})
		}
	})
}

// toasts 的语义图标（lucide 风格描边，currentColor 跟随主题色）。
var toastIcons = map[toastKind]*ui.SVG{
	toastInfo:    ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M12 11v5M12 8h.01"/></svg>`)),
	toastSuccess: ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="m8.5 12.5 2.5 2.5 4.5-5"/></svg>`)),
	toastWarning: ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 4 2.8 19a1.5 1.5 0 0 0 1.3 2.2h15.8a1.5 1.5 0 0 0 1.3-2.2L12 4Z"/><path d="M12 9v5M12 17.5h.01"/></svg>`)),
	toastError:   ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="m9 9 6 6m0-6-6 6"/></svg>`)),
}

// workArea 是标题栏与设置之间的工作区：文件列表或内嵌预览，
// 占满剩余高度；间距由外层列的 Gap 提供。
func (a *App) workArea(c *ui.Context, th theme.Theme) {
	ui.Column(c).Grow(1).Children(func() {
		if a.pv.open {
			a.previewInline(c, th)
		} else {
			a.fileArea(c, th)
		}
	})
}

// header 是标题栏：应用名与文件数徽标。
func (a *App) header(c *ui.Context) {
	ui.Row(c).Gap(theme.Space2).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "PixGo").FontSize(theme.FontXL).Bold()
		if n := a.NumFiles(); n > 0 {
			ui.Badge(c, fmt.Sprintf("%d 张", n)).MarginStart(ui.Auto)
		}
	})
}

// fileArea 是文件列表区；空列表时显示引导提示。
func (a *App) fileArea(c *ui.Context, th theme.Theme) {
	if a.NumFiles() == 0 {
		ui.Column(c).Grow(1).Center().Gap(theme.Space1p5).Children(func() {
			ui.Text(c, "尚未添加图片").FontSize(theme.FontBase).TextColor(th.MutedForeground)
			ui.Text(c, "点击「添加图片」选择文件，或直接把图片拖进窗口").TextColor(th.MutedForeground)
		})
		return
	}
	list := ui.List(
		c,
		&a.list, a.NumFiles(),
		func(i int) { a.fileRow(c, th, i) }).Grow(1).Gap(theme.Space2)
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
func (a *App) fileRow(c *ui.Context, th theme.Theme, i int) {
	selected := a.sel == i
	// 选中行铺一层低透明度的强调色（混到窗口底色上），避免整行实心蓝
	// 过于抢眼；文字仍用常规颜色。
	bg := ui.Transparent
	if selected {
		bg = th.Accent
	}
	statusColor := th.MutedForeground
	if a.RowFailed(i) {
		statusColor = th.Destructive
	}

	ui.Row(c).Gap(theme.Space3).AlignItems(ui.Center).
		PaddingX(theme.Space2p5).PaddingY(theme.Space1p5).
		Radius(th.Radius).Background(bg).Children(func() {
		ui.Column(c).Grow(1).Gap(theme.Space0p5).Children(func() {
			ui.Row(c).Gap(theme.Space2).AlignItems(ui.Center).Children(func() {
				ui.Text(c, a.RowName(i)).Bold().Grow(1).Ellipsis("…").TextColor(th.Foreground)
			})
			ui.Text(c, a.RowSummary(i)).FontSize(theme.FontXS).TextColor(th.MutedForeground)
		})
		// 状态放在两层文字之外，随外层 Row 垂直居中，而不是贴着文件名。
		if s := a.RowStatus(i); s != "" {
			ui.Text(c, s).FontSize(theme.FontXS).TextColor(statusColor)
		}
		if a.Running() {
			return // 转换中不提供行内操作
		}
		ui.Row(c).Gap(theme.Space1p5).AlignItems(ui.Center).Children(func() {
			if appui.SmallButton(c, "预览").Clicked() {
				a.OpenPreview(i)
			}
			if appui.SmallButton(c, "裁剪").Clicked() {
				a.OpenCrop(i)
			}
			if appui.SmallButton(c, "✕").Clicked() {
				a.removeAt = i
				c.Invalidate() // 下一帧开始、列表构建之前再移除
			}
		})
	})
}

// settings 是转换设置区：编辑当前选中文件的参数。
// 参数按阅读顺序排列，列数随窗口宽度切换（一项/两项/四项一行），
// 具体换行由 Flex 按每项的 basis 自动完成。
func (a *App) settings(c *ui.Context, th theme.Theme) {
	st, enabled := a.editSettings()
	// 尺寸输入框的文本缓存按文件区分，切换选中项时不会闪出上一个文件的值。
	fileKey := ""
	if r := a.current(); r != nil {
		fileKey = r.job.SourcePath
	}

	format := func() {
		appui.Param(c, "目标格式", func() {
			ui.Select(c, &st.targetFormat, FormatNames())
		})
	}
	quality := func() {
		appui.Param(c, "质量", func() {
			ui.Row(c).Gap(theme.Space2p5).AlignItems(ui.Center).Children(func() {
				// 滑块随窗口拉伸，保持足够长的调节行程。
				ui.StepSlider(c, &st.quality, 10, 100, 5).Grow(1)
				ui.Textf(c, "%d", int(st.quality)).Width(theme.Space7).TextAlign(ui.Center)
			})
		})
	}
	maxSize := func() {
		appui.Param(c, "调整大小", func() {
			// 原始预设显示源图像素宽高且只读；编辑输入框即转为自定义。
			w, h := a.sizeDisplay(st)
			readOnly := st.sizePreset == "原始"
			row := ui.Row(c).Gap(theme.Space2p5).AlignItems(ui.Center)
			row.Children(func() {
				if ui.Select(c, &st.sizePreset, SizePresetNames()).Changed() {
					a.applySizePreset(st)
				}
				ui.Text(c, "宽").TextColor(th.MutedForeground)
				if appui.NumberInput(c, row, sizeInputKey{"宽", fileKey}, &w, 0, 10000, readOnly) {
					st.sizePreset = "自定义"
					st.maxWidth = w
					st.maxHeight = a.heightFor(st, st.maxWidth)
				}
				ui.Text(c, "高").TextColor(th.MutedForeground)
				if appui.NumberInput(c, row, sizeInputKey{"高", fileKey}, &h, 0, 10000, readOnly) {
					st.sizePreset = "自定义"
					st.maxHeight = h
					st.maxWidth = a.widthFor(st, st.maxHeight)
				}
			})
		})
	}
	outDir := func() {
		appui.Param(c, "输出目录", func() {
			ui.Row(c).Gap(theme.Space2).AlignItems(ui.Center).Children(func() {
				ui.TextInput(c, &st.outputDir).Placeholder("默认保存到原图所在目录").Grow(1)
				if ui.Button(c, "选择").Clicked() {
					a.PickOutputDir()
				}
			})
		})
	}

	// 目标格式、输出目录、调整大小、质量依次排列，列数随窗口宽度切换。
	cells := []func(){format, outDir, maxSize}
	if a.QualityVisible(st.targetFormat) {
		cells = append(cells, quality)
	}

	ui.Column(c).Gap(theme.Space3).Disabled(!enabled).Children(func() {
		appui.ResponsiveGrid(c, cells...)
	})
}

// sizeInputKey 区分不同文件、不同字段的尺寸输入框文本缓存。
type sizeInputKey struct {
	field string
	file  string
}

// actions 是底部操作栏：进度条在按钮行上方，之后是添加、清空、
// 状态文本、开始转换。
func (a *App) actions(c *ui.Context, th theme.Theme) {
	ui.Column(c).Gap(theme.Space3).Children(func() {
		// 进度条在按钮行上方；转换开始后一直保留，完成时停在 100%，
		// 清空列表后随统计归零而隐藏。
		if a.Running() || a.total > 0 {
			ui.Row(c).Gap(theme.Space2).AlignItems(ui.Center).Children(func() {
				ui.Progress(c, a.Progress()).Grow(1)
				ui.Textf(c, "%d%%", int(math.Round(a.Progress()*100))).TextColor(th.MutedForeground)
			})
		}
		ui.Row(c).Gap(theme.Space3).AlignItems(ui.Center).Children(func() {
			if ui.PrimaryButton(c, "添加图片").Clicked() {
				a.AddFiles()
			}
			if ui.Button(c, "清空").Disabled(a.Running()).Clicked() {
				a.Clear()
			}
			ui.Text(c, a.StatusText()).TextColor(a.statusColor(c, th))
			if a.Running() {
				ui.Spinner(c)
			}
			if ui.PrimaryButton(c, "开始转换").MarginStart(ui.Auto).Disabled(a.Running()).Clicked() {
				a.Start()
			}
		})
	})
}

// statusColor 按运行结果选择状态文本颜色。shadcn/ui 没有 success 角色，
// 成功状态直接使用 MyGo 主题的原始颜色。
func (a *App) statusColor(c *ui.Context, th theme.Theme) ui.Color {
	if a.running || a.done == 0 {
		return th.MutedForeground
	}
	if a.failed > 0 {
		return th.Destructive
	}
	return c.Theme().Success
}

// previewInline 是内嵌在上方面板的预览视图：分「对比」与「裁剪」两页。
func (a *App) previewInline(c *ui.Context, th theme.Theme) {
	a.maybeSimulate()
	ui.Column(c).FillWidth().Grow(1).Gap(theme.Space2).Children(func() {
		ui.Row(c).Gap(theme.Space2).AlignItems(ui.Center).Children(func() {
			ui.Text(c, filepath.Base(a.previewPath())).Bold().Grow(1).Ellipsis("…")
			ui.Segmented(c, &a.pv.tab, "对比", "裁剪")
			if ui.Button(c, "关闭预览").Clicked() {
				a.pv.open = false
			}
		})
		if a.pv.tab == 1 {
			a.cropPage(c, th)
			return
		}
		a.comparePage(c, th)
	})
}

// comparePage 是对比页：分割对比 + 统计与操作提示。
// 底部信息栏的高度与裁剪页共用 token，切换标签时画布不跳动。
func (a *App) comparePage(c *ui.Context, th theme.Theme) {
	a.compareBox(c, th)
	ui.Row(c).Height(theme.Space8).Gap(theme.Space2).AlignItems(ui.Center).Children(func() {
		switch {
		case a.pv.busy:
			ui.Spinner(c)
			ui.Text(c, "正在生成模拟结果…").TextColor(th.MutedForeground)
		case a.pv.err != "":
			ui.Text(c, a.pv.err).TextColor(th.Destructive)
		default:
			ui.Text(c, a.pv.stats).TextColor(th.MutedForeground)
		}
	})
}

// cropPage 是裁剪页：画布在上，选区信息与操作按钮在下方（与对比页一致）。
func (a *App) cropPage(c *ui.Context, th theme.Theme) {
	a.ensureCropBox()
	a.cropBox(c, th)
	ui.Row(c).Height(theme.Space8).Gap(theme.Space2).AlignItems(ui.Center).Children(func() {
		if sel := a.pv.cropRect; !sel.Empty() {
			ui.Textf(c, "选区 %d×%d，输出即该尺寸", sel.Dx(), sel.Dy()).TextColor(th.MutedForeground)
		} else {
			ui.Text(c, "正在等待图片加载…").TextColor(th.MutedForeground)
		}
		if appui.SmallButton(c, "重置").MarginStart(ui.Auto).Clicked() {
			a.ResetCrop()
		}
		if appui.SmallPrimaryButton(c, "应用裁剪").Disabled(!a.HasCropSelection()).Clicked() {
			a.ApplyCrop()
		}
	})
}

// compareBox 用自绘元素实现分割对比：左=当前设置的模拟输出，右=原图，
// 可拖动分割线；角标标出两侧内容。图像按 Contain 适配（与裁剪页一致）。
func (a *App) compareBox(c *ui.Context, th theme.Theme) {
	box := ui.Box(c).FillWidth().Grow(1).Clip().Background(th.Muted).Cursor(a.compareCursor())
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
		// 分割线与手柄采用「深色描边 + 白色主体」的双色画法：纯白在浅色
		// 图片上会看不见，深色描边保证在明暗图片上都有足够对比。
		p.Line(splitX, dr.Y, splitX, dr.Y+dr.H, 2*theme.Space0p5, theme.Black.Alpha(theme.Opacity40))
		p.Line(splitX, dr.Y, splitX, dr.Y+dr.H, theme.Space0p5, theme.White)
		handle := theme.Space2
		ring := theme.SpacePx
		p.Fill(ui.Rect{
			X: splitX - handle - ring, Y: dr.Y + dr.H/2 - handle - ring,
			W: (handle + ring) * 2, H: (handle + ring) * 2,
		}, theme.Black.Alpha(theme.Opacity40), handle+ring)
		p.Fill(ui.Rect{
			X: splitX - handle, Y: dr.Y + dr.H/2 - handle,
			W: handle * 2, H: handle * 2,
		}, theme.White, handle)

		// 角标：标出两侧内容（主题的 Inverse 色可能为透明，用显式深色）。
		pill := func(x float32, s string) {
			appui.Pill(p, ui.Rect{X: x, Y: r.Y + theme.Space2, W: appui.PillWidth(s), H: theme.Space6}, s)
		}
		pill(r.X+theme.Space2, "转换预览")
		pill(r.X+r.W-theme.Space2-appui.PillWidth("原图"), "原图")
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
			if !a.pv.splitDrag && math.Abs(float64(wx)-float64(splitX)) <= float64(theme.Space4) {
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
	if math.Abs(float64(pv.cmpX)-float64(splitX)) <= float64(theme.Space4) {
		return ui.CursorResizeEW
	}
	return ui.CursorDefault
}

// cropBox 是裁剪画布：原图 Contain 适配，选区外压暗，白框 + 手柄 +
// 尺寸角标；指针交互交给 CropFrame。
func (a *App) cropBox(c *ui.Context, th theme.Theme) {
	box := ui.Box(c).FillWidth().Grow(1).Clip().Background(th.Muted).Cursor(a.HoverCursor())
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
	p.Fill(ui.Rect{X: dr.X, Y: dr.Y, W: dr.W, H: sr.Y - dr.Y}, theme.Black.Alpha(theme.Opacity50), 0)                        // 上
	p.Fill(ui.Rect{X: dr.X, Y: sr.Y + sr.H, W: dr.W, H: dr.Y + dr.H - (sr.Y + sr.H)}, theme.Black.Alpha(theme.Opacity50), 0) // 下
	p.Fill(ui.Rect{X: dr.X, Y: sr.Y, W: sr.X - dr.X, H: sr.H}, theme.Black.Alpha(theme.Opacity50), 0)                        // 左
	p.Fill(ui.Rect{X: sr.X + sr.W, Y: sr.Y, W: dr.X + dr.W - (sr.X + sr.W), H: sr.H}, theme.Black.Alpha(theme.Opacity50), 0) // 右

	p.Stroke(sr, theme.White, 0, theme.Space0p5)
	// 角与边中点的手柄，尺寸与命中判定一致（所见即可抓取）。
	for _, z := range handleZones(sr, handleCorner, handleEdge) {
		p.Fill(z.r, theme.White, theme.Space0p5)
	}

	// 尺寸角标：选区右下角内侧，越界时贴画布右下角。
	label := fmt.Sprintf("%d×%d", sel.Dx(), sel.Dy())
	lw := appui.PillWidth(label)
	inset := theme.Space6 + theme.Space1
	lx := min(sr.X+sr.W-lw, r.X+r.W-lw)
	ly := min(sr.Y+sr.H-inset, r.Y+r.H-inset)
	appui.Pill(p, ui.Rect{X: lx, Y: ly, W: lw, H: theme.Space6}, label)
}

// imageFitRect 计算图像在对比/裁剪画布内的 Contain 绘制区域，
// 四周留出少量边距，使贴边的选区角/边手柄仍在画布内可抓取。
func imageFitRect(box ui.Rect, b image.Rectangle) ui.Rect {
	m := theme.Space1p5
	return fitContainRect(ui.Rect{
		X: box.X + m, Y: box.Y + m,
		W: box.W - 2*m, H: box.H - 2*m,
	}, b)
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
