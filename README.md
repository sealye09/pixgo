# pixgo

图片压缩与格式转换桌面工具，基于 [MyGo](https://github.com/egoist/mygo) 的 **native UI mode** 构建：纯 Go、无 cgo、无 Web 前端，界面由 GPU 绘制。

## 开发

工具链由 [mise](https://mise.jdx.dev) 管理（Go、golangci-lint，见 `.mise.toml`）：

```sh
mise run dev    # 开发模式，热重载
mise run test   # 运行测试（视图测试无需打开窗口）
mise run lint   # 静态检查
mise run fmt    # 代码格式化
mise run check  # lint + test
mise run build  # 打包应用（输出到 build/）
```

## 功能

- **压缩与转换**：JPEG / PNG / GIF / BMP / TIFF / WebP 互转，质量滑块、输出宽高等比缩放（预设常用尺寸、宽高联动）、输出目录可选
- **对比预览**：单张图片前后对比，分割线可拖动（左为当前设置的模拟输出、右为原图），实时显示体积与尺寸统计
- **裁剪**：在独立标签页中按输出长宽比给出默认选区框，拖动角/边调节、框内移动、框外重选，输出即选区尺寸
- **WebP**：编码为无损 VP8L（纯 Go 实现 [nativewebp](https://github.com/HugoSmits86/nativewebp)，无 cgo）；解码任意来源
- **顺手细节**：把图片拖进窗口即可添加、轻提示（toast）、悬停提示、空列表引导、失败红色/成功绿色状态

## 架构

```
main.go              入口：窗口与生命周期
internal/
  app/               应用状态与视图（MyGo ui.View），仅在主线程改状态
    theme/           design tokens：token.go 为 Tailwind 默认刻度，theme.go 映射 shadcn/ui 语义色
    ui/              共享界面组件：参数单元、小按钮、数字输入、响应式网格、画布角标
  core/              转换管线：解码 → 操作（缩放）→ 编码，任务模型与并发调度
  imgfmt/            图像格式注册表：可插拔 codec（编解码器）
```

视图与组件只从 `app/theme` 取设计值，不写裸数字；相同控件统一走 `app/ui`，
改间距、字号或断点时只动设计 token。新增格式只需在 `internal/imgfmt`
新增一个文件并调用 `Register`，UI 与管线无需改动。
后续可扩展：WebP/AVIF 有损编码（cgo codec）、动图转换、EXIF 方向等。

## 工程化

- **githooks**：[lefthook](https://lefthook.dev)，克隆后执行一次 `mise exec -- lefthook install`。
  pre-commit 自动执行 gofumpt 格式化（重新暂存）→ golangci-lint → go test。
- **format / lint**：golangci-lint v2（`.golangci.yml`），`mise run fmt` / `mise run lint`。
- **工具链**：mise（`.mise.toml`）固定 Go 1.27.3 与 golangci-lint 版本。

## 已知限制

- GIF 只处理首帧，动图转换会丢失动画。
- WebP 编码为无损 VP8L；有损 VP8（更小体积）需要 cgo libwebp，暂不支持。
- 未处理 EXIF 方向信息，带方向标记的手机照片转换后可能横竖颠倒。

## License

暂无（未发布）。
