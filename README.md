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

## 架构

```
main.go              入口：窗口与生命周期
internal/
  app/               应用状态与视图（MyGo ui.View），仅在主线程改状态
  core/              转换管线：解码 → 操作（缩放）→ 编码，任务模型与并发调度
  imgfmt/            图像格式注册表：可插拔 codec（编解码器）
```

新增格式只需在 `internal/imgfmt` 新增一个文件并调用 `Register`，UI 与管线无需改动。
后续可扩展：WebP/AVIF 编码（cgo codec）、动图转换、EXIF 方向、拖拽导入（MyGo 原生支持 DnD）等。

## 工程化

- **githooks**：[lefthook](https://lefthook.dev)，克隆后执行一次 `mise exec -- lefthook install`。
  pre-commit 自动执行 gofumpt 格式化（重新暂存）→ golangci-lint → go test。
- **format / lint**：golangci-lint v2（`.golangci.yml`），`mise run fmt` / `mise run lint`。
- **工具链**：mise（`.mise.toml`）固定 Go 1.27.3 与 golangci-lint 版本。

## 已知限制

- GIF 只处理首帧，动图转换会丢失动画。
- WebP 仅支持解码（作为来源）；编码需要 cgo libwebp，架构上已预留注册位。
- 未处理 EXIF 方向信息，带方向标记的手机照片转换后可能横竖颠倒。

## License

暂无（未发布）。
