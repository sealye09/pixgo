package app

import (
	"image"
	"math"

	"github.com/egoist/mygo/ui"
)

// 裁剪交互的最小选区边长（源图像素）。
const cropMinPix = 8

// 裁剪手柄的命中/绘制尺寸：角为方形边长，边为中点标记的边长。
// 命中判定与画布绘制共用，保证看到的手柄即可抓取。
const (
	handleCorner = 12
	handleEdge   = 7
)

// cropHandle 标识裁剪框的交互部位：整体移动、新框选、边/角缩放。
type cropHandle uint8

const (
	cropNone cropHandle = iota
	cropMove
	cropDraw
	cropN
	cropS
	cropE
	cropW
	cropNW
	cropNE
	cropSW
	cropSE
)

// cropDrag 是一次裁剪拖动的状态；mode 为 cropNone 表示未在拖动。
type cropDrag struct {
	mode   cropHandle
	orig   image.Rectangle // 按下时的选区（move/resize 的基准）
	anchor image.Point     // 按下点的像素坐标（move/draw 的起点）
}

// cursor 返回该部位对应的鼠标指针样式。
func (h cropHandle) cursor() ui.Cursor {
	switch h {
	case cropN, cropS:
		return ui.CursorResizeNS
	case cropE, cropW:
		return ui.CursorResizeEW
	case cropNW, cropSE:
		return ui.CursorResizeNWSE
	case cropNE, cropSW:
		return ui.CursorResizeNESW
	case cropMove:
		return ui.CursorGrab
	}
	return ui.CursorCrosshair
}

// handleZones 返回选区屏幕矩形上的可交互部位（角在前优先命中）。
// corner 是角的命中边长，edge 是边的命中带宽。
func handleZones(sel ui.Rect, corner, edge float32) []struct {
	h cropHandle
	r ui.Rect
} {
	cx, cy := sel.X+sel.W/2, sel.Y+sel.H/2
	sq := func(x, y float32) ui.Rect {
		return ui.Rect{X: x - corner/2, Y: y - corner/2, W: corner, H: corner}
	}
	band := func(x, y float32) ui.Rect {
		return ui.Rect{X: x - edge/2, Y: y - edge/2, W: edge, H: edge}
	}
	return []struct {
		h cropHandle
		r ui.Rect
	}{
		{cropNW, sq(sel.X, sel.Y)},
		{cropNE, sq(sel.X+sel.W, sel.Y)},
		{cropSW, sq(sel.X, sel.Y+sel.H)},
		{cropSE, sq(sel.X+sel.W, sel.Y+sel.H)},
		{cropN, band(cx, sel.Y)},
		{cropS, band(cx, sel.Y+sel.H)},
		{cropW, band(sel.X, cy)},
		{cropE, band(sel.X+sel.W, cy)},
	}
}

// hitHandle 判断屏幕坐标落在选区的哪个交互部位上。
func hitHandle(sel ui.Rect, x, y float32) cropHandle {
	for _, z := range handleZones(sel, handleCorner, handleEdge) {
		if z.r.Contains(x, y) {
			return z.h
		}
	}
	if sel.Contains(x, y) {
		return cropMove
	}
	return cropDraw
}

// nearestHandle 在指针落在选区外（hitHandle 返回 cropDraw）时，
// 返回按方位最近的角/边缩放部位，使框外拖动变为调整现有选区。
func nearestHandle(sel ui.Rect, x, y float32) cropHandle {
	west, east := x <= sel.X, x >= sel.X+sel.W
	north, south := y <= sel.Y, y >= sel.Y+sel.H
	switch {
	case west && north:
		return cropNW
	case east && north:
		return cropNE
	case west && south:
		return cropSW
	case east && south:
		return cropSE
	case west:
		return cropW
	case east:
		return cropE
	case north:
		return cropN
	case south:
		return cropS
	}
	return cropMove
}

// defaultCropRect 给出进入裁剪页时的默认选区：尺寸取「调整大小」的
// 输出宽高，居中放置；输出大于原图时按比例缩到原图内，输出宽高
// 未知时（原始尺寸）为整张图。
func defaultCropRect(b image.Rectangle, maxW, maxH int) image.Rectangle {
	if maxW <= 0 || maxH <= 0 {
		return b
	}
	w, h := float64(maxW), float64(maxH)
	if s := min(1, float64(b.Dx())/w, float64(b.Dy())/h); s < 1 {
		w, h = w*s, h*s
	}
	cw := min(max(1, int(math.Round(w))), b.Dx())
	ch := min(max(1, int(math.Round(h))), b.Dy())
	x0 := b.Min.X + (b.Dx()-cw)/2
	y0 := b.Min.Y + (b.Dy()-ch)/2
	return image.Rect(x0, y0, x0+cw, y0+ch)
}

// movedCrop 平移选区；出界时贴边停住。
func movedCrop(orig image.Rectangle, from, to image.Point, b image.Rectangle) image.Rectangle {
	dx, dy := to.X-from.X, to.Y-from.Y
	r := orig.Add(image.Point{X: dx, Y: dy})
	if r.Min.X < b.Min.X {
		r = r.Add(image.Point{X: b.Min.X - r.Min.X, Y: 0})
	}
	if r.Min.Y < b.Min.Y {
		r = r.Add(image.Point{X: 0, Y: b.Min.Y - r.Min.Y})
	}
	if r.Max.X > b.Max.X {
		r = r.Add(image.Point{X: b.Max.X - r.Max.X, Y: 0})
	}
	if r.Max.Y > b.Max.Y {
		r = r.Add(image.Point{X: 0, Y: b.Max.Y - r.Max.Y})
	}
	return r
}

// resizeCrop 把选区受部位 h 影响的边拖到 pt，约束最小边长与图像范围。
func resizeCrop(cur image.Rectangle, h cropHandle, pt image.Point, b image.Rectangle) image.Rectangle {
	r := cur
	setX0 := func(v int) { r.Min.X = min(max(v, b.Min.X), r.Max.X-cropMinPix) }
	setX1 := func(v int) { r.Max.X = max(min(v, b.Max.X), r.Min.X+cropMinPix) }
	setY0 := func(v int) { r.Min.Y = min(max(v, b.Min.Y), r.Max.Y-cropMinPix) }
	setY1 := func(v int) { r.Max.Y = max(min(v, b.Max.Y), r.Min.Y+cropMinPix) }
	switch h {
	case cropW, cropNW, cropSW:
		setX0(pt.X)
	}
	switch h {
	case cropE, cropNE, cropSE:
		setX1(pt.X)
	}
	switch h {
	case cropN, cropNW, cropNE:
		setY0(pt.Y)
	}
	switch h {
	case cropS, cropSW, cropSE:
		setY1(pt.Y)
	}
	return r
}

// resizeCropLocked 在锁定输出长宽比时调整选区：角手柄以对角为锚点
// 等比缩放（不能单独改变宽或高），上下/左右边手柄与自由模式一致、
// 只调整高/宽单个维度；结果约束在图像范围内、不小于最小边长。
func resizeCropLocked(cur image.Rectangle, h cropHandle, pt image.Point, b image.Rectangle, aspect float64) image.Rectangle {
	if aspect <= 0 {
		return resizeCrop(cur, h, pt, b)
	}
	minW := cropMinPix * max(1, aspect) // 最小驱动边长，保证两条边都达标
	px, py := float64(pt.X), float64(pt.Y)

	switch h {
	case cropNW, cropNE, cropSW, cropSE:
		// 角手柄：以对角为锚点，宽度由指针驱动，高度按比例推导。
		ax, ay := float64(cur.Min.X), float64(cur.Min.Y)
		switch h {
		case cropNW:
			ax, ay = float64(cur.Max.X), float64(cur.Max.Y)
		case cropNE:
			ax, ay = float64(cur.Min.X), float64(cur.Max.Y)
		case cropSW:
			ax, ay = float64(cur.Max.X), float64(cur.Min.Y)
		}
		w := max(math.Abs(px-ax), math.Abs(py-ay)*aspect)
		w = max(w, minW)
		spanX := float64(b.Max.X) - ax // 拖动方向上锚点到边界的距离
		if px < ax {
			spanX = ax - float64(b.Min.X)
		}
		spanY := float64(b.Max.Y) - ay
		if py < ay {
			spanY = ay - float64(b.Min.Y)
		}
		w = min(w, spanX, spanY*aspect)
		hgt := w / aspect
		// 按手柄所在侧从锚点展开：东侧向右、西侧向左、北侧向上、南侧向下。
		var x0, y0 float64
		if h == cropNE || h == cropSE {
			x0 = ax
		} else {
			x0 = ax - w
		}
		if h == cropSE || h == cropSW {
			y0 = ay
		} else {
			y0 = ay - hgt
		}
		return image.Rect(int(x0), int(y0), int(x0+w), int(y0+hgt))
	}
	// 边手柄：只调单个维度（左右调宽、上下调高）。
	return resizeCrop(cur, h, pt, b)
}

// cropViewMap 是裁剪画布的屏幕↔像素映射：dr 为图像的实际绘制区域，
// b 为源图边界。
type cropViewMap struct {
	dr ui.Rect
	b  image.Rectangle
}

// toPix 把屏幕坐标换算为源图像素坐标（截断到图像范围内）。
func (m cropViewMap) toPix(x, y float32) image.Point {
	if m.dr.W <= 0 || m.dr.H <= 0 || m.b.Empty() {
		return image.Point{}
	}
	px := int((x - m.dr.X) / m.dr.W * float32(m.b.Dx()))
	py := int((y - m.dr.Y) / m.dr.H * float32(m.b.Dy()))
	return image.Point{
		X: min(max(px, 0), m.b.Dx()),
		Y: min(max(py, 0), m.b.Dy()),
	}
}

// selRect 把源图像素选区换算为屏幕矩形。
func (m cropViewMap) selRect(sel image.Rectangle) ui.Rect {
	if m.b.Empty() {
		return ui.Rect{}
	}
	sx := m.dr.X + m.dr.W*float32(sel.Min.X)/float32(m.b.Dx())
	sy := m.dr.Y + m.dr.H*float32(sel.Min.Y)/float32(m.b.Dy())
	sw := m.dr.W * float32(sel.Dx()) / float32(m.b.Dx())
	sh := m.dr.H * float32(sel.Dy()) / float32(m.b.Dy())
	return ui.Rect{X: sx, Y: sy, W: sw, H: sh}
}
