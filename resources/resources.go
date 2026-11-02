// Package resources 内嵌随应用分发的静态资源：窗口图标与界面图标。
package resources

import "embed"

// Icons 是 resources/icons 下的 SVG 图标，文件名（去掉 .svg）即图标名。
//
//go:embed icons/*.svg
var Icons embed.FS

// Icon 返回名为 name 的 SVG 内容（name 不带扩展名）。
// 图标在编译期由 embed 打包，缺失时返回 nil，调用方按需回退。
func Icon(name string) []byte {
	b, err := Icons.ReadFile("icons/" + name + ".svg")
	if err != nil {
		return nil
	}
	return b
}
