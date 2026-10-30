package app

import (
	"fmt"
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
		a.fileArea(c, t)
		ui.Divider(c)
		a.settings(c, t)
		a.actions(c, t)
	})

	a.previewModal(c)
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
		if ui.Button(c, "预览").Tooltip("对比原图与当前设置的效果").Clicked() {
			a.OpenPreview(i)
		}
		if ui.Button(c, "✕").Tooltip("从列表移除").Clicked() {
			a.Remove(i)
		}
	})
}

// settings 是转换设置区：每个参数一行 = 可见标签 + 控件 + 右侧说明文字。
func (a *App) settings(c *ui.Context, t *ui.Theme) {
	a.paramRow(c, t, "目标格式", "转换后的图片格式；JPEG 有损可调质量，WebP 为无损", func() {
		ui.Select(c, &a.targetFormat, FormatNames()).
			Tooltip("选择输出格式；WebP 为无损编码")
	})
	if a.QualityVisible() {
		a.paramRow(c, t, "质量", "数值越低体积越小、画质越差；仅对 JPEG 生效", func() {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.StepSlider(c, &a.quality, 10, 100, 5).
					Tooltip("数值越低体积越小、画质越差")
				ui.Textf(c, "%d", int(a.quality)).Width(28).TextAlign(ui.Center)
			})
		})
	}
	a.paramRow(c, t, "最大宽度（像素）", "超过此宽度的图片会等比缩小；0 表示保持原尺寸", func() {
		ui.NumberInput(c, &a.maxWidth, 0, 10000, 50).
			Tooltip("超过此宽度的图片等比缩小；0 表示不缩放")
	})
	a.paramRow(c, t, "输出目录", "留空则保存到原图所在目录；点「选择…」指定其他目录", func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Grow(1).Children(func() {
			ui.TextInput(c, &a.outputDir).Placeholder("默认保存到原图所在目录").Grow(1)
			if ui.Button(c, "选择…").Tooltip("选择输出目录").Clicked() {
				a.PickOutputDir()
			}
		})
	})

	// WebP 不显示质量滑块，补充说明其编码方式。
	if f, ok := imgfmt.ByName(strings.ToLower(a.targetFormat)); ok && f.Name == "webp" {
		ui.Text(c, "WebP 输出为无损编码，体积通常远小于 PNG").TextColor(t.TextMuted)
	}
}

// paramRow 渲染一个参数行：Field 提供可见标签与控件，右侧固定宽列放说明文字。
func (a *App) paramRow(c *ui.Context, t *ui.Theme, label, hint string, control func()) {
	ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Field(c, label, control).Grow(1)
		ui.Text(c, hint).TextColor(t.TextMuted).Width(300)
	})
}

// actions 是底部操作栏：添加、清空、开始转换，以及进度与状态。
func (a *App) actions(c *ui.Context, t *ui.Theme) {
	ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
		if ui.PrimaryButton(c, "添加图片").Tooltip("支持 JPG、PNG、GIF、BMP、TIFF、WebP").Clicked() {
			a.AddFiles()
		}
		if ui.Button(c, "清空").Tooltip("移除全部图片").Disabled(a.Running()).Clicked() {
			a.Clear()
		}
		ui.Spacer(c)
		if ui.PrimaryButton(c, "开始转换").
			Tooltip(fmt.Sprintf("把列表中的 %d 张图片按当前设置转换", a.NumFiles())).
			Disabled(a.Running()).Clicked() {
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

// previewModal 是前后对比预览弹窗：分割视图 + 滑块 + 统计。
func (a *App) previewModal(c *ui.Context) {
	if !a.pv.open {
		return
	}
	a.maybeSimulate()
	ui.Modal(c, &a.pv.open, func() {
		t := c.Theme()
		ui.Column(c).Gap(10).Padding(16).Width(660).Background(t.Background).Radius(10).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, filepath.Base(a.previewPath())).Bold().Grow(1).Ellipsis("…")
				if ui.Button(c, "关闭").Clicked() {
					a.pv.open = false
				}
			})
			a.compareBox(c, t)
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "转换预览").TextColor(t.TextMuted)
				ui.Slider(c, &a.pv.split, 0, 100).Grow(1).Tooltip("拖动分割线或图片调整对比位置")
				ui.Text(c, "原图").TextColor(t.TextMuted)
			})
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
			ui.Text(c, "左半为当前设置的模拟输出，右半为原图；在图片上拖动或用滑块对比").TextColor(t.TextMuted)
		})
	})
}

// compareBox 用自绘元素实现分割对比：左半画模拟输出，右半画原图，
// 中间是可拖动的分割线与手柄。
func (a *App) compareBox(c *ui.Context, t *ui.Theme) {
	box := ui.Box(c).FillWidth().Height(320).Clip().Background(t.Surface).Cursor(ui.CursorResizeColumn)
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		if a.pv.srcB == nil {
			return
		}
		p.Image(a.pv.srcB, r, ui.Cover)
		if a.pv.outB == nil {
			return
		}
		splitX := r.X + r.W*float32(a.pv.split)/100
		p.Clip(ui.Rect{X: r.X, Y: r.Y, W: splitX - r.X, H: r.H}, 0, func() {
			p.Image(a.pv.outB, r, ui.Cover)
		})
		white := ui.RGB(255, 255, 255)
		p.Line(splitX, r.Y, splitX, r.Y+r.H, 2, white)
		const handle = 9
		p.Fill(ui.Rect{X: splitX - handle, Y: r.Y + r.H/2 - handle, W: handle * 2, H: handle * 2}, white, handle)
	})
	// 按住拖动（或点击）调整分割位置；查询指针让元素持续接收移动帧。
	if x, _, _ := box.PointerPosition(); box.Pressed() {
		if w := box.Bounds().W; w > 0 {
			frac := min(max(x/w, 0), 1)
			a.pv.split = float64(frac) * 100
		}
	}
}
