package main

import (
	"log"
	"pixgo/internal/app"

	"github.com/egoist/mygo"
)

func main() {
	a := app.New()
	mygo.App.WhenReady(func() {
		a.SetWindow(mygo.NewWindow(mygo.WindowOptions{
			Title:     "PixGo — 图片压缩与格式转换",
			Width:     1080,
			Height:    720,
			MinWidth:  880,
			MinHeight: 640,
			// 记住上次的窗口位置与大小（v2：默认尺寸升级，弃用旧记录）。
			StateKey: "main-v2",
			// 窗口内容由 MyGo 绘制的原生 UI，而非网页。
			Content: a.View(),
		}))
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
