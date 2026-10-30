package app

import (
	"image"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestDefaultCropRect 验证默认裁剪框：按输出长宽比取居中最大矩形，
// 无输出尺寸时为整张图。
func TestDefaultCropRect(t *testing.T) {
	b := image.Rect(0, 0, 200, 100)

	if got := defaultCropRect(b, 0, 0); got != b {
		t.Errorf("无输出尺寸应为整张图, got %v", got)
	}
	// 16:9 在 2:1 图上：高受限（ch=100, cw=177），左右居中
	got := defaultCropRect(b, 1600, 900)
	want := image.Rect(11, 0, 188, 100)
	if got != want {
		t.Errorf("16:9 默认框 = %v, 期望 %v", got, want)
	}
	// 1:1 在 2:1 图上：宽受限
	got = defaultCropRect(b, 1, 1)
	if got.Dx() != 100 || got.Dy() != 100 || got.Min.X != 50 {
		t.Errorf("1:1 默认框 = %v", got)
	}
	// 带偏移的图像边界
	off := image.Rect(10, 20, 210, 120)
	got = defaultCropRect(off, 1, 1)
	if got.Min.X != 60 || got.Min.Y != 20 || got.Max.X != 160 || got.Max.Y != 120 {
		t.Errorf("偏移边界默认框 = %v", got)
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

// TestDrawnCrop 验证框外拖动新建选区的归一化与约束。
func TestDrawnCrop(t *testing.T) {
	b := image.Rect(0, 0, 200, 100)
	// 反向拖动自动归一化
	got := drawnCrop(image.Point{X: 100, Y: 80}, image.Point{X: 20, Y: 10}, b)
	want := image.Rect(20, 10, 100, 80)
	if got != want {
		t.Errorf("反向框选 = %v, 期望 %v", got, want)
	}
	// 拖出边界裁回
	got = drawnCrop(image.Point{X: 190, Y: 90}, image.Point{X: 250, Y: 150}, b)
	want = image.Rect(190, 90, 200, 100)
	if got != want {
		t.Errorf("越界框选 = %v, 期望 %v", got, want)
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
