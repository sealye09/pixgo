// Package appui 提供 app 的共享界面组件：参数单元、小号按钮、
// 数字输入框、响应式网格与画布角标。组件只依赖 design tokens 和
// mygo ui，不接触 App 状态，供各页面复用同一套设计规范。
package appui

import (
	"pixgo/internal/app/theme"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

// Param 渲染一个参数单元：标签在上，控件在下。
func Param(c *ui.Context, label string, control func()) {
	ui.Column(c).Gap(theme.ParamLabelGap).Children(func() {
		ui.Text(c, label)
		control()
	})
}

// SmallButton 是行内操作与预览底栏使用的小号次级按钮。
func SmallButton(c *ui.Context, label string) ui.Element {
	return ui.Button(c, label).
		FontSize(theme.FontSmall).
		PaddingY(theme.SmallButtonPadY).
		PaddingX(theme.SmallButtonPadX)
}

// SmallPrimaryButton 是小号的主操作按钮。
func SmallPrimaryButton(c *ui.Context, label string) ui.Element {
	return ui.PrimaryButton(c, label).
		FontSize(theme.FontSmall).
		PaddingY(theme.SmallButtonPadY).
		PaddingX(theme.SmallButtonPadX)
}

// focusKey 给 NumberInput 的聚焦缓存加一层命名空间，避免与文本缓存
// 使用相同 key 时冲突。
type focusKey struct{ key any }

// NumberInput 是没有步进按钮的数字输入框：编辑的文本为范围内数字时
// 立即写回 *v 并报告变化（与 ui.NumberInput 一致），失焦后显示当前值。
// 文本状态以 key 挂在 host 元素上，随元素创建与销毁。
func NumberInput(c *ui.Context, host ui.Element, key any, v *float64, lo, hi float64, disabled bool) bool {
	text := ui.Local(host, key, func() string { return strconv.FormatFloat(*v, 'f', -1, 64) })
	focused := ui.Local(host, focusKey{key}, func() bool { return false })
	// 上一帧未聚焦时，把外部改动（切换预设、裁剪等）立即反映到输入框；
	// 正在编辑时保留用户输入的原始文本。
	if !*focused {
		*text = strconv.FormatFloat(*v, 'f', -1, 64)
	}
	in := ui.TextInput(c, text).Width(theme.NumberInputWidth).Disabled(disabled)
	if in.Changed() {
		if x, err := strconv.ParseFloat(strings.TrimSpace(*text), 64); err == nil && x >= lo && x <= hi {
			*v = x
			*focused = in.Focused()
			return true
		}
	}
	*focused = in.Focused()
	return false
}

// ResponsiveGrid 把 cells 排成 1/2/4 列：窄窗口一项一行，常规宽度
// 两项一行，足够宽时四项一行。换行由 Flex 按每项的 basis 自动完成。
func ResponsiveGrid(c *ui.Context, cells ...func()) {
	basis := theme.BasisTwoColumns
	if w, _ := c.Size(); w < theme.OneColumnBelow {
		basis = theme.BasisOneColumn
	} else if w >= theme.FourColumnsFrom {
		basis = theme.BasisFourColumns
	}
	ui.Row(c).Gap(theme.ParamCellGap).Wrap().AlignItems(ui.Start).Children(func() {
		for _, build := range cells {
			ui.Column(c).Grow(1).BasisPercent(basis).Children(build)
		}
	})
}

// TextWidth 估算文本绘制宽度：CJK 等全宽字符按字号，其余按 0.6 倍。
func TextWidth(s string, size float32) float32 {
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

// PillWidth 返回角标条的宽度：文字宽度加上左右内边距。
func PillWidth(s string) float32 {
	return TextWidth(s, theme.PillFontSize) + 2*theme.PillPaddingX
}

// Pill 在 r 内画圆角深色条，并居中显示文字，用于画布角标。
func Pill(p *ui.Painter, r ui.Rect, s string) {
	p.Fill(r, theme.PillBg, theme.PillRadius)
	p.Text(
		r.X+(r.W-TextWidth(s, theme.PillFontSize))/2,
		r.Y+(r.H-theme.PillLineHeight)/2,
		s, theme.PillFontSize, theme.OnImage,
	)
}
