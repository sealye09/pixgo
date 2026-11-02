// Package theme 定义 PixGo 的设计系统：token.go 存放 Tailwind CSS 的
// 原始 token；本文件把 MyGo 的 ui.Theme 解析为 shadcn/ui 风格的语义
// 颜色角色（background/foreground、card、popover、primary、secondary、
// muted、accent、destructive、border、input、ring、radius）。视图只用
// 这些角色，shadcn/ui 没有的角色直接使用 token.go 的原始 token。
package theme

import "github.com/egoist/mygo/ui"

// Theme 是 shadcn/ui 风格的语义主题。颜色角色全部来自 MyGo 主题，
// 因此无需为明暗模式各写一套值。
type Theme struct {
	Background ui.Color
	Foreground ui.Color

	Card           ui.Color
	CardForeground ui.Color

	Popover           ui.Color
	PopoverForeground ui.Color

	Primary           ui.Color
	PrimaryForeground ui.Color

	Secondary           ui.Color
	SecondaryForeground ui.Color

	Muted           ui.Color
	MutedForeground ui.Color

	Accent           ui.Color
	AccentForeground ui.Color

	Destructive           ui.Color
	DestructiveForeground ui.Color

	Border ui.Color
	Input  ui.Color
	Ring   ui.Color

	// Radius 对应 shadcn/ui 的 --radius；MyGo 默认 6px 即 rounded-md。
	Radius float32
}

// From 把 MyGo 主题解析为语义主题。accent 用强调色低透明度混到窗口
// 背景上，作为列表选中态的底色，避免整行实心强调色过于抢眼。
func From(t *ui.Theme) Theme {
	return Theme{
		Background: t.Background,
		Foreground: t.Text,

		// shadcn/ui 的 card 与 popover 用背景色加边框形成层次。
		Card:              t.Background,
		CardForeground:    t.Text,
		Popover:           t.Background,
		PopoverForeground: t.Text,

		Primary:           t.Accent,
		PrimaryForeground: t.AccentText,

		Secondary:           t.Surface,
		SecondaryForeground: t.Text,

		Muted:           t.Surface,
		MutedForeground: t.TextMuted,

		Accent:           t.Accent.Alpha(Opacity10).Over(t.Background),
		AccentForeground: t.Text,

		Destructive:           t.Danger,
		DestructiveForeground: t.AccentText,

		Border: t.Border,
		Input:  t.Border,
		Ring:   t.Focus,

		Radius: t.Radius,
	}
}
