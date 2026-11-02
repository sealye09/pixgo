package theme

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// From 是界面颜色进入语义角色的唯一入口，映射错了会整体偏色，
// 因此逐项对齐 MyGo 主题。
func TestFromMapsSemanticRoles(t *testing.T) {
	base := ui.LightTheme()
	th := From(base)

	cases := []struct {
		name string
		got  ui.Color
		want ui.Color
	}{
		{"background", th.Background, base.Background},
		{"foreground", th.Foreground, base.Text},
		{"card", th.Card, base.Background},
		{"cardForeground", th.CardForeground, base.Text},
		{"popover", th.Popover, base.Background},
		{"popoverForeground", th.PopoverForeground, base.Text},
		{"primary", th.Primary, base.Accent},
		{"primaryForeground", th.PrimaryForeground, base.AccentText},
		{"secondary", th.Secondary, base.Surface},
		{"secondaryForeground", th.SecondaryForeground, base.Text},
		{"muted", th.Muted, base.Surface},
		{"mutedForeground", th.MutedForeground, base.TextMuted},
		{"accentForeground", th.AccentForeground, base.Text},
		{"destructive", th.Destructive, base.Danger},
		{"destructiveForeground", th.DestructiveForeground, base.AccentText},
		{"border", th.Border, base.Border},
		{"input", th.Input, base.Border},
		{"ring", th.Ring, base.Focus},
		{"success", th.Success, base.Success},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}
	if th.Radius != base.Radius {
		t.Errorf("radius = %v, want %v", th.Radius, base.Radius)
	}

	wantAccent := base.Accent.Alpha(RowActiveAlpha).Over(base.Background)
	if th.Accent != wantAccent {
		t.Errorf("accent = %v, want %v", th.Accent, wantAccent)
	}
}
