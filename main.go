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
			Width:     720,
			Height:    540,
			MinWidth:  560,
			MinHeight: 440,
			// 记住上次的窗口位置与大小。
			StateKey: "main",
			// 窗口内容由 MyGo 绘制的原生 UI，而非网页。
			Content: a.View(),
		}))
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
