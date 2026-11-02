package app

import (
	"image"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestDefaultCropRect 验证默认裁剪框取「调整大小」的输出尺寸并居中，
// 输出大于原图时等比缩到原图内，无输出尺寸时为整张图。
func TestDefaultCropRect(t *testing.T) {
	b := image.Rect(0, 0, 200, 100)

	if got := defaultCropRect(b, 0, 0); got != b {
		t.Errorf("无输出尺寸应为整张图, got %v", got)
	}
	// 输出 160×80：按输出尺寸居中放置
	got := defaultCropRect(b, 160, 80)
	want := image.Rect(20, 10, 180, 90)
	if got != want {
		t.Errorf("160×80 默认框 = %v, 期望 %v", got, want)
	}
	// 输出大于原图：等比缩到原图内（16:9 高受限，宽 178）
	got = defaultCropRect(b, 1600, 900)
	want = image.Rect(11, 0, 189, 100)
	if got != want {
		t.Errorf("超大输出默认框 = %v, 期望 %v", got, want)
	}
	// 带偏移的图像边界
	off := image.Rect(10, 20, 210, 120)
	got = defaultCropRect(off, 100, 50)
	want = image.Rect(60, 45, 160, 95)
	if got != want {
		t.Errorf("偏移边界默认框 = %v, 期望 %v", got, want)
	}
}

// TestHitHandle 验证裁剪框交互部位命中。
func TestHitHandle(t *testing.T) {
	sel := ui.Rect{X: 100, Y: 100, W: 200, H: 100}
	cases := []struct {
		x, y float32
		want cropHandle
	}{
		{100, 100, cropNW},   // 左上角
		{300, 200, cropSE},   // 右下角
		{300, 100, cropNE},   // 右上角
		{200, 100, cropN},    // 上边中点
		{300, 150, cropE},    // 右边中点
		{200, 150, cropMove}, // 框内
		{50, 50, cropDraw},   // 框外
	}
	for _, tc := range cases {
		if got := hitHandle(sel, tc.x, tc.y); got != tc.want {
			t.Errorf("hitHandle(%v,%v) = %v, 期望 %v", tc.x, tc.y, got, tc.want)
		}
	}
}

// TestResizeCrop 验证边/角缩放的最小尺寸与范围约束。
func TestResizeCrop(t *testing.T) {
	b := image.Rect(0, 0, 200, 100)
	full := image.Rect(0, 0, 200, 100)

	// west 边收到 10
	got := resizeCrop(full, cropW, image.Point{X: 10, Y: 40}, b)
	if got.Min.X != 10 || got.Max.X != 200 {
		t.Errorf("west 缩放 = %v", got)
	}
	// west 边越左界被钳制
	got = resizeCrop(full, cropW, image.Point{X: -5, Y: 40}, b)
	if got.Min.X != 0 {
		t.Errorf("west 越界应钳制, got %v", got)
	}
	// west 边超过最小边长限制
	got = resizeCrop(full, cropW, image.Point{X: 199, Y: 40}, b)
	if got.Dx() < cropMinPix {
		t.Errorf("不应小于最小边长, got %v", got)
	}
	// 角缩放同时动两条边
	got = resizeCrop(full, cropSE, image.Point{X: 150, Y: 80}, b)
	if got.Max.X != 150 || got.Max.Y != 80 {
		t.Errorf("SE 角缩放 = %v", got)
	}
	// 东边往左拖过西边：钳制为最小宽度
	got = resizeCrop(image.Rect(0, 0, 20, 100), cropE, image.Point{X: 2, Y: 50}, b)
	if got.Min.X+cropMinPix != got.Max.X {
		t.Errorf("east 过拖应保持最小宽度, got %v", got)
	}
}

// TestResizeCropLocked 验证锁定输出长宽比时的调整：四角等比缩放，
// 边手柄只调单个维度；结果约束在图像范围内且不小于最小边长。
func TestResizeCropLocked(t *testing.T) {
	const aspect = 2.0
	b := image.Rect(0, 0, 400, 200)

	// 四角等比：以对角为锚点、保持输出比例、越界时钳制。
	corners := []struct {
		name string
		cur  image.Rectangle
		h    cropHandle
		pt   image.Point
		want image.Rectangle
	}{
		{"SE 角以对角为锚点等比放大", image.Rect(100, 50, 200, 100), cropSE, image.Point{X: 300, Y: 100}, image.Rect(100, 50, 300, 150)},
		{"NE 角以对角为锚点等比放大", image.Rect(100, 50, 200, 100), cropNE, image.Point{X: 250, Y: 25}, image.Rect(100, 25, 250, 100)},
		{"NW 角以对角为锚点等比放大", image.Rect(100, 50, 200, 100), cropNW, image.Point{X: 50, Y: 25}, image.Rect(50, 25, 200, 100)},
		{"SE 角放大在图像右下角钳制且保持比例", image.Rect(200, 100, 300, 150), cropSE, image.Point{X: 500, Y: 250}, image.Rect(200, 100, 400, 200)},
	}
	for _, tc := range corners {
		got := resizeCropLocked(tc.cur, tc.h, tc.pt, b, aspect)
		if got != tc.want {
			t.Errorf("%s: got %v, 期望 %v", tc.name, got, tc.want)
			continue
		}
		if !got.In(b) {
			t.Errorf("%s: 结果 %v 越出图像范围 %v", tc.name, got, b)
		}
		if got.Dx() != 2*got.Dy() {
			t.Errorf("%s: 结果 %v 不满足 2:1 比例", tc.name, got)
		}
		if got.Dx() < cropMinPix || got.Dy() < cropMinPix {
			t.Errorf("%s: 结果 %v 小于最小边长 %d", tc.name, got, cropMinPix)
		}
	}

	// 边手柄只调单轴：左右改宽、上下改高，另一轴保持不变。
	edges := []struct {
		name string
		cur  image.Rectangle
		h    cropHandle
		pt   image.Point
		want image.Rectangle
	}{
		{"E 边只调宽度", image.Rect(100, 75, 200, 125), cropE, image.Point{X: 300, Y: 99}, image.Rect(100, 75, 300, 125)},
		{"E 边拖过锚点保持最小宽度", image.Rect(100, 75, 200, 125), cropE, image.Point{X: 95, Y: 100}, image.Rect(100, 75, 108, 125)},
		{"W 边只调宽度", image.Rect(100, 75, 200, 125), cropW, image.Point{X: 20, Y: 100}, image.Rect(20, 75, 200, 125)},
		{"S 边只调高度", image.Rect(100, 50, 200, 100), cropS, image.Point{X: 150, Y: 175}, image.Rect(100, 50, 200, 175)},
		{"N 边只调高度", image.Rect(100, 50, 200, 100), cropN, image.Point{X: 150, Y: 10}, image.Rect(100, 10, 200, 100)},
	}
	for _, tc := range edges {
		got := resizeCropLocked(tc.cur, tc.h, tc.pt, b, aspect)
		if got != tc.want {
			t.Errorf("%s: got %v, 期望 %v", tc.name, got, tc.want)
			continue
		}
		if !got.In(b) {
			t.Errorf("%s: 结果 %v 越出图像范围 %v", tc.name, got, b)
		}
		if (tc.h == cropE || tc.h == cropW) && (got.Min.Y != tc.cur.Min.Y || got.Max.Y != tc.cur.Max.Y) {
			t.Errorf("%s: 高度不应变化, got %v", tc.name, got)
		}
		if (tc.h == cropN || tc.h == cropS) && (got.Min.X != tc.cur.Min.X || got.Max.X != tc.cur.Max.X) {
			t.Errorf("%s: 宽度不应变化, got %v", tc.name, got)
		}
		if got.Dx() < cropMinPix || got.Dy() < cropMinPix {
			t.Errorf("%s: 结果 %v 小于最小边长 %d", tc.name, got, cropMinPix)
		}
	}
}

// TestMovedCrop 验证选区平移与贴边。
func TestMovedCrop(t *testing.T) {
	b := image.Rect(0, 0, 200, 100)
	orig := image.Rect(50, 25, 150, 75)

	got := movedCrop(orig, image.Point{X: 60, Y: 30}, image.Point{X: 90, Y: 45}, b)
	want := image.Rect(80, 40, 180, 90)
	if got != want {
		t.Errorf("平移 = %v, 期望 %v", got, want)
	}
	// 拖出右边界贴边停住
	got = movedCrop(orig, image.Point{X: 100, Y: 50}, image.Point{X: 300, Y: 200}, b)
	want = image.Rect(100, 50, 200, 100)
	if got != want {
		t.Errorf("出界平移应贴边 = %v, 期望 %v", got, want)
	}
}

// TestCropAspect 验证四角锁定比例：输出宽高均设置时按输出比例，
// 否则回退到源图比例（原始尺寸）。
func TestCropAspect(t *testing.T) {
	a := New()
	a.pv.srcImg = image.Rect(0, 0, 300, 200) // 源图 3:2
	if got := a.cropAspect(); got != 1.5 {
		t.Errorf("未设置输出宽高时应按源图比例 1.5, got %v", got)
	}
	a.defaults.maxWidth, a.defaults.maxHeight = 1920, 1080
	if got := a.cropAspect(); got != a.defaults.maxWidth/a.defaults.maxHeight {
		t.Errorf("输出宽高已设置时应按输出比例, got %v", got)
	}
}

// TestNearestHandle 验证框外按下时选中最近方位的角/边进行调整。
func TestNearestHandle(t *testing.T) {
	sel := ui.Rect{X: 100, Y: 100, W: 200, H: 100}
	cases := []struct {
		x, y float32
		want cropHandle
	}{
		{50, 80, cropNW},   // 左上方向
		{350, 80, cropNE},  // 右上方向
		{50, 250, cropSW},  // 左下方向
		{350, 250, cropSE}, // 右下方向
		{50, 150, cropW},   // 正左
		{350, 150, cropE},  // 正右
		{200, 50, cropN},   // 正上
		{200, 250, cropS},  // 正下
	}
	for _, tc := range cases {
		if got := nearestHandle(sel, tc.x, tc.y); got != tc.want {
			t.Errorf("nearestHandle(%v,%v) = %v, 期望 %v", tc.x, tc.y, got, tc.want)
		}
	}
}

// TestCropViewMap 验证屏幕坐标与源图像素坐标的双向映射。
func TestCropViewMap(t *testing.T) {
	vm := cropViewMap{dr: ui.Rect{X: 10, Y: 10, W: 100, H: 50}, b: image.Rect(0, 0, 200, 100)}
	if pt := vm.toPix(60, 35); pt.X != 100 || pt.Y != 50 {
		t.Errorf("toPix 中心 = %v, 期望 (100,50)", pt)
	}
	if pt := vm.toPix(-5, 200); pt.X != 0 || pt.Y != 100 {
		t.Errorf("toPix 越界应钳制 = %v", pt)
	}
	if sr := vm.selRect(image.Rect(0, 0, 200, 100)); sr.X != 10 || sr.Y != 10 || sr.W != 100 || sr.H != 50 {
		t.Errorf("selRect 全图 = %v", sr)
	}
}
