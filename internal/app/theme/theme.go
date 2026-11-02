// Package theme 定义 PixGo 的设计系统：token.go 存放对齐 Tailwind CSS
// 默认刻度的原始 token 与布局语义 token；本文件把 MyGo 的 ui.Theme 解析
// 为 shadcn/ui 风格的语义颜色角色（background/foreground、card、popover、
// primary、secondary、muted、accent、destructive、border、input、ring、
// radius）。视图只用这些角色，不直接读 ui.Theme 字段，从而自动跟随
// 系统的明暗外观。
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

	// Success 不在 shadcn/ui 的角色里，但 MyGo 主题用它表示成功状态，
	// 转换结果需要区分成功与失败。
	Success ui.Color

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

		Accent:           t.Accent.Alpha(RowActiveAlpha).Over(t.Background),
		AccentForeground: t.Text,

		Destructive:           t.Danger,
		DestructiveForeground: t.AccentText,

		Border: t.Border,
		Input:  t.Border,
		Ring:   t.Focus,

		Success: t.Success,

		Radius: t.Radius,
	}
}

// --- 布局语义 token ---
// 这些是应用自己的语义值，只由 token.go 的 Tailwind 原始 token 组合，
// 不直接写裸数字。

// 页面、标题与空状态。
const (
	PagePadding    float32 = Space4
	SectionGap     float32 = Space3
	TitleFontSize  float32 = FontXL
	HeaderGap      float32 = Space2
	EmptyTitleSize float32 = FontBase
	EmptyStateGap  float32 = Space1p5
)

// 文件列表行。选中态取 Tailwind 默认的 10% 不透明度。
const (
	ListGap        float32 = Space2
	RowGap         float32 = Space3
	RowPaddingX    float32 = Space2p5
	RowPaddingY    float32 = Space1p5
	RowTextGap     float32 = Space0p5
	RowLineGap     float32 = Space2
	RowActionGap   float32 = Space1p5
	RowActiveAlpha float32 = Opacity10
)

// 设置区。
const (
	SettingsGap       float32 = Space3
	ParamGap          float32 = Space2p5
	ParamLabelGap     float32 = Space1p5
	ParamCellGap      float32 = Space6
	ControlGap        float32 = Space2
	NumberInputWidth  float32 = Space20
	QualityValueWidth float32 = Space7
)

// 设置区响应式列数与百分比 basis。百分比为 24px 列间距留出余量，
// 因此两项一行用 48%、四项一行用 23%。
const (
	OneColumnBelow   float32 = ScreenMD
	FourColumnsFrom  float32 = Screen2XL
	BasisOneColumn   float32 = 100
	BasisTwoColumns  float32 = 48
	BasisFourColumns float32 = 23
)

// 字号与小按钮。字号统一走 Tailwind text-xs；内边距对应 px-2 / py-1.5。
const (
	FontCaption     float32 = FontXS
	FontSmall       float32 = FontXS
	SmallButtonPadX float32 = Space2
	SmallButtonPadY float32 = Space1p5
)

// 预览、画布与选区。压暗层取 Tailwind 默认的 50% 不透明度。
const (
	PreviewFooterHeight  float32 = Space8
	SplitGrab            float32 = Space4
	SplitLineWidth       float32 = Space0p5
	SplitHandleRadius    float32 = Space2p5
	ImageMargin          float32 = Space1p5
	DimAlpha             float32 = Opacity50
	SelectionStrokeWidth float32 = Space0p5
	HandleRadius         float32 = Space0p5
)

// 画布角标。
const (
	PillFontSize   float32 = FontXS
	PillLineHeight float32 = Leading4
	PillHeight     float32 = Space6
	PillPaddingX   float32 = Space2p5
	PillRadius     float32 = RadiusMD
	PillInset      float32 = Space1
	PillEdge       float32 = Space2
	PillBgAlpha    float32 = Opacity70
)

// 画布覆盖色：压在图片上的分割线、手柄与角标。界面表面与文字颜色
// 走上面的语义主题，只有覆盖层固定用黑白，以保证在任意图片上都清晰。
var (
	OnImage = White
	Dim     = Black.Alpha(DimAlpha)
	PillBg  = Black.Alpha(PillBgAlpha)
)
