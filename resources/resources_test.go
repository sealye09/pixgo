package resources

import "testing"

// TestIcon 验证图标资源已内嵌，未知名称返回 nil 供调用方回退。
func TestIcon(t *testing.T) {
	if len(Icon("info")) == 0 {
		t.Fatal("info 图标未内嵌")
	}
	if got := Icon("no-such-icon"); got != nil {
		t.Fatalf("未知图标应返回 nil，实际 %d 字节", len(got))
	}
}
