package imgfmt

import (
	"bytes"
	"image"
	"testing"
)

func testImage() image.Image {
	m := image.NewNRGBA(image.Rect(0, 0, 64, 48))
	for y := 0; y < 48; y++ {
		for x := 0; x < 64; x++ {
			i := m.PixOffset(x, y)
			m.Pix[i] = uint8(x * 4)
			m.Pix[i+1] = uint8(y * 5)
			m.Pix[i+2] = 128
			m.Pix[i+3] = 255
		}
	}
	return m
}

func TestByExtension(t *testing.T) {
	for _, ext := range []string{".jpg", ".JPG", ".jpeg"} {
		f, ok := ByExtension(ext)
		if !ok || f.Name != "jpeg" {
			t.Errorf("ByExtension(%q) = %v, %v; 期望 jpeg", ext, f, ok)
		}
	}
	if _, ok := ByExtension(".heic"); ok {
		t.Error("未注册的扩展名不应命中")
	}
}

func TestFormatsOrder(t *testing.T) {
	got := Formats()
	if len(got) == 0 {
		t.Fatal("没有注册任何格式")
	}
	// 契约：按名称排序，顺序稳定不依赖文件编译顺序。
	for i := 1; i < len(got); i++ {
		if got[i-1].Name >= got[i].Name {
			t.Errorf("格式列表未按名称排序: %q 在 %q 之前", got[i-1].Name, got[i].Name)
		}
	}
	var names []string
	for _, f := range EncodableFormats() {
		names = append(names, f.Name)
		if !f.Encodable {
			t.Errorf("EncodableFormats 中混入不可编码格式 %s", f.Name)
		}
	}
	for _, want := range []string{"jpeg", "png", "gif", "bmp", "tiff", "webp"} {
		found := false
		for _, n := range names {
			if n == want {
				found = true
			}
		}
		if !found {
			t.Errorf("EncodableFormats 缺少 %s: %v", want, names)
		}
	}
	if _, ok := ByName("webp"); !ok {
		t.Error("webp 应已注册（解码用）")
	}
}

func TestRoundTrip(t *testing.T) {
	src := testImage()
	for _, f := range EncodableFormats() {
		enc, err := EncoderOf(f.Name)
		if err != nil {
			t.Fatalf("%s: %v", f.Name, err)
		}
		dec, err := DecoderOf(f.Name)
		if err != nil {
			t.Fatalf("%s: %v", f.Name, err)
		}
		var buf bytes.Buffer
		if err := enc(&buf, src, EncodeOptions{Quality: 85}); err != nil {
			t.Fatalf("%s 编码失败: %v", f.Name, err)
		}
		m, err := dec(bytes.NewReader(buf.Bytes()))
		if err != nil {
			t.Fatalf("%s 解码失败: %v", f.Name, err)
		}
		if got := m.Bounds(); got != src.Bounds() {
			t.Errorf("%s 往返后尺寸变化: %v -> %v", f.Name, src.Bounds(), got)
		}
	}
}

// TestQualityClamp 验证质量参数的边界修正。
func TestQualityClamp(t *testing.T) {
	if got := qualityOrDefault(0); got != 85 {
		t.Errorf("未设置质量时应返回默认值, got %d", got)
	}
	if got := qualityOrDefault(150); got != 85 {
		t.Errorf("超出范围的质量应返回默认值, got %d", got)
	}
	if got := qualityOrDefault(42); got != 42 {
		t.Errorf("合法质量被修改, got %d", got)
	}
}
