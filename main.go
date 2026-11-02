package main

import (
	_ "embed"
	"log"
	"pixgo/internal/app"

	"github.com/egoist/mygo"
)

// appIcon 与打包配置默认使用的 resources/icon.png 保持一致，
// 让开发模式下的窗口/任务栏图标也不是 MyGo 的默认图标。
//
//go:embed resources/icon.png
var appIcon []byte

func main() {
	a := app.New()
	mygo.App.WhenReady(func() {
		w := mygo.NewWindow(mygo.WindowOptions{
			Title:     "PixGo",
			Width:     1080,
			Height:    720,
			MinWidth:  880,
			MinHeight: 640,
			StateKey:  "main",
			// 窗口内容由 MyGo 绘制的原生 UI，而非网页。
			Content: a.View(),
		})
		if err := w.SetIcon(appIcon); err != nil {
			log.Printf("设置窗口图标失败: %v", err)
		}
		a.SetWindow(w)
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
