package app

import (
	"github.com/egoist/mygo/ui"
)

// View 返回可供窗口使用的界面内容。
func (a *App) View() *ui.Content { return ui.View(a.view) }

// view 构建窗口的每一帧：文件列表、转换设置与底部操作栏。
func (a *App) view(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(10).Padding(16).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "PixGo").FontSize(20).Bold()
			ui.Text(c, "图片压缩与格式转换").TextColor(t.TextMuted)
		})

		// 文件列表，占据剩余空间。
		ui.List(c, nil, a.NumFiles(), func(i int) { a.fileRow(c, i) }).Grow(1)

		// 转换设置。
		ui.Row(c).Gap(16).AlignItems(ui.Center).Children(func() {
			ui.Select(c, &a.targetFormat, FormatNames()).Label("目标格式")
			if a.QualityVisible() {
				ui.StepSlider(c, &a.quality, 10, 100, 5).Label("质量")
			}
			ui.NumberInput(c, &a.maxWidth, 0, 10000, 50).Label("最大宽度(0=不缩放)")
		})

		// 输出目录。
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.TextInput(c, &a.outputDir).Placeholder("默认保存到原图所在目录").Label("输出目录").Grow(1)
			if ui.Button(c, "选择…").Clicked() {
				a.PickOutputDir()
			}
		})

		// 底部操作栏。
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			if ui.PrimaryButton(c, "添加图片").Clicked() {
				a.AddFiles()
			}
			if ui.Button(c, "清空").Clicked() {
				a.Clear()
			}
			ui.Spacer(c)
			if ui.PrimaryButton(c, "开始转换").Clicked() {
				a.Start()
			}
		})

		// 进度与状态。
		if a.Running() {
			ui.Progress(c, a.Progress())
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, a.StatusText()).TextColor(t.TextMuted).Grow(1)
			if a.Running() {
				ui.Spinner(c)
			}
		})
	})
}

// fileRow 渲染文件列表的一行：文件名、转换状态与移除按钮。
func (a *App) fileRow(c *ui.Context, i int) {
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, a.RowName(i)).Grow(1)
		if s := a.RowStatus(i); s != "" {
			ui.Text(c, s).TextColor(c.Theme().TextMuted)
		}
		if !a.Running() && ui.Button(c, "✕").Clicked() {
			a.Remove(i)
		}
	})
}
