package app

import (
	"image"

	"github.com/egoist/mygo/ui"
)

// 裁剪交互的最小选区边长（源图像素）。
const cropMinPix = 8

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
	const corner, edge = 12, 7
	for _, z := range handleZones(sel, corner, edge) {
		if z.r.Contains(x, y) {
			return z.h
		}
	}
	if sel.Contains(x, y) {
		return cropMove
	}
	return cropDraw
}

// defaultCropRect 给出进入裁剪页时的默认选区：优先按输出长宽比
// （maxW 与 maxH 均有效时）取居中的最大矩形，否则整张图。
func defaultCropRect(b image.Rectangle, maxW, maxH int) image.Rectangle {
	if maxW <= 0 || maxH <= 0 {
		return b
	}
	w, h := float64(b.Dx()), float64(b.Dy())
	aspect := float64(maxW) / float64(maxH)
	cw, ch := w, w/aspect
	if ch > h {
		ch, cw = h, h*aspect
	}
	if cw > w {
		cw = w
	}
	if ch > h {
		ch = h
	}
	x0 := b.Min.X + int((w-cw)/2)
	y0 := b.Min.Y + int((h-ch)/2)
	return image.Rect(x0, y0, x0+int(cw), y0+int(ch))
}

// drawnCrop 由拖动两点构造新选区（归一化并约束在图像范围内）。
func drawnCrop(anchor, pt image.Point, b image.Rectangle) image.Rectangle {
	return fitCropRect(rectFrom(anchor, pt), b)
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

// fitCropRect 把选区约束回图像范围，并保证不小于最小边长。
func fitCropRect(r image.Rectangle, b image.Rectangle) image.Rectangle {
	r = r.Intersect(b)
	if r.Empty() {
		return image.Rectangle{}
	}
	if dx := r.Dx(); dx < cropMinPix {
		if r.Max.X+cropMinPix-dx <= b.Max.X {
			r.Max.X = r.Min.X + cropMinPix
		} else {
			r.Min.X = r.Max.X - cropMinPix
		}
	}
	if dy := r.Dy(); dy < cropMinPix {
		if r.Max.Y+cropMinPix-dy <= b.Max.Y {
			r.Max.Y = r.Min.Y + cropMinPix
		} else {
			r.Min.Y = r.Max.Y - cropMinPix
		}
	}
	return r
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
