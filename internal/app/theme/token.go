package theme

import "github.com/egoist/mygo/ui"

// 本文件只存放 Tailwind CSS 默认设计系统的原始 token，不包含任何
// 应用自定义的语义值。语义 token 由 theme.go 组合这些原始 token 得到。
// 数值按根字号 16px 折算：间距 1 = 0.25rem = 4px。

// 间距：Tailwind spacing scale（n × 0.25rem）。
const (
	Space0   float32 = 0
	SpacePx  float32 = 1
	Space0p5 float32 = 2
	Space1   float32 = 4
	Space1p5 float32 = 6
	Space2   float32 = 8
	Space2p5 float32 = 10
	Space3   float32 = 12
	Space3p5 float32 = 14
	Space4   float32 = 16
	Space5   float32 = 20
	Space6   float32 = 24
	Space7   float32 = 28
	Space8   float32 = 32
	Space9   float32 = 36
	Space10  float32 = 40
	Space11  float32 = 44
	Space12  float32 = 48
	Space14  float32 = 56
	Space16  float32 = 64
	Space20  float32 = 80
	Space24  float32 = 96
	Space28  float32 = 112
	Space32  float32 = 128
	Space36  float32 = 144
	Space40  float32 = 160
	Space44  float32 = 176
	Space48  float32 = 192
	Space52  float32 = 208
	Space56  float32 = 224
	Space60  float32 = 240
	Space64  float32 = 256
	Space72  float32 = 288
	Space80  float32 = 320
	Space96  float32 = 384
)

// 字号：Tailwind fontSize scale。
const (
	FontXS   float32 = 12
	FontSM   float32 = 14
	FontBase float32 = 16
	FontLG   float32 = 18
	FontXL   float32 = 20
	Font2XL  float32 = 24
	Font3XL  float32 = 30
	Font4XL  float32 = 36
	Font5XL  float32 = 48
	Font6XL  float32 = 60
	Font7XL  float32 = 72
	Font8XL  float32 = 96
	Font9XL  float32 = 128
)

// 行高：Tailwind leading scale，倍数档位与固定像素档位。
const (
	Leading3       float32 = 12
	Leading4       float32 = 16
	Leading5       float32 = 20
	Leading6       float32 = 24
	Leading7       float32 = 28
	Leading8       float32 = 32
	Leading9       float32 = 36
	Leading10      float32 = 40
	LeadingNone    float32 = 1
	LeadingTight   float32 = 1.25
	LeadingSnug    float32 = 1.375
	LeadingNormal  float32 = 1.5
	LeadingRelaxed float32 = 1.625
	LeadingLoose   float32 = 2
)

// 字重：Tailwind fontWeight scale。
const (
	WeightThin       int = 100
	WeightExtraLight int = 200
	WeightLight      int = 300
	WeightNormal     int = 400
	WeightMedium     int = 500
	WeightSemiBold   int = 600
	WeightBold       int = 700
	WeightExtraBold  int = 800
	WeightBlack      int = 900
)

// 圆角：Tailwind borderRadius scale。
const (
	RadiusNone float32 = 0
	RadiusSM   float32 = 2
	Radius     float32 = 4 // Tailwind DEFAULT
	RadiusMD   float32 = 6
	RadiusLG   float32 = 8
	RadiusXL   float32 = 12
	Radius2XL  float32 = 16
	Radius3XL  float32 = 24
	RadiusFull float32 = 9999
)

// 断点：Tailwind screens。
const (
	ScreenSM  float32 = 640
	ScreenMD  float32 = 768
	ScreenLG  float32 = 1024
	ScreenXL  float32 = 1280
	Screen2XL float32 = 1536
)

// 不透明度：Tailwind opacity scale。
const (
	Opacity0   float32 = 0
	Opacity5   float32 = 0.05
	Opacity10  float32 = 0.10
	Opacity20  float32 = 0.20
	Opacity25  float32 = 0.25
	Opacity30  float32 = 0.30
	Opacity40  float32 = 0.40
	Opacity50  float32 = 0.50
	Opacity60  float32 = 0.60
	Opacity70  float32 = 0.70
	Opacity75  float32 = 0.75
	Opacity80  float32 = 0.80
	Opacity90  float32 = 0.90
	Opacity95  float32 = 0.95
	Opacity100 float32 = 1
)

// 原始颜色：Tailwind 内置的 white / black。
var (
	White = ui.RGB(255, 255, 255)
	Black = ui.RGB(0, 0, 0)
)
