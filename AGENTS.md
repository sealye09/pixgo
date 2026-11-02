PixGo 是纯 Go 的桌面图片压缩与格式转换工具，界面使用 MyGo native UI
（`github.com/egoist/mygo/ui`），无 Web 前端、无 cgo。与用户交流使用中文。

## 常用命令

- `mise run dev`：开发模式运行（热重载）
- `mise run test` 或 `go test ./...`：运行全部测试
- `mise run lint` 或 `golangci-lint run`：静态检查
- `mise run fmt` 或 `golangci-lint fmt`：格式化
- `mise run check`：lint + test
- `go tool mygo vet ./...`：检查 MyGo 的构建值捕获、生命周期与并发误用
- 只格式化本次改动涉及的文件，不要全量格式化；未经用户明确要求不要提交 commit。

## 架构

```
main.go             入口：窗口与生命周期
internal/app/       应用状态与视图，仅在主线程修改状态
  theme/            design tokens（Tailwind 默认刻度 + 语义 token）
  ui/               共享界面组件（package appui）
internal/core/      转换管线：解码 → 裁剪 → 缩放 → 编码，任务模型与并发调度
internal/imgfmt/    图像格式注册表与可插拔 codec
resources/          内嵌静态资源：应用图标与 SVG 界面图标（package resources）
```

- 依赖方向：`main → app → core → imgfmt`；`app` 可读 `imgfmt` 的格式元数据。
  不要反向依赖，`core`/`imgfmt` 不依赖 UI；`resources` 是叶子包，只被 `main`/`app` 读取。
- 转换逻辑放在 `core`；预览模拟与正式转换应共用 `core` 的图像准备逻辑。
- 新增图片格式只在 `internal/imgfmt` 新增一个文件并调用 `Register`，
  UI 与转换管线无需改动。

## 设计规范

- 所有间距、字号、控件尺寸、圆角、断点与画布覆盖色都从 `internal/app/theme`
  取值，视图和组件里不写裸数字。
- `theme/token.go` 只放 Tailwind CSS 默认 scale 的原始 token（间距 1 = 4px；
  字号 xs=12 / sm=14 / base=16 / xl=20；圆角 md=6；断点 md=768 / 2xl=1536），
  不掺应用自定义值；`theme.go` 只放 shadcn/ui 语义色角色。
- 间距、字号、圆角与断点直接使用原始 token（`Space4`、`FontXL`、
  `RadiusMD`、`ScreenMD` 等），不再加一层自定义语义 token。
- 至少被两个视图使用的控件放进 `internal/app/ui`（参数单元、小按钮、
  数字输入、响应式网格、画布角标），不要复制样式代码。
- 颜色使用 shadcn/ui 语义角色：`th := theme.From(c.Theme())` 后取
  `Foreground` / `Muted` / `MutedForeground` / `Accent` / `Destructive` /
  `Border` 等，不直接读 `ui.Theme` 的 Surface / Text 字段。shadcn/ui 没有
  的角色（成功状态、画布覆盖层）直接用 `ui.Theme` 原始字段或黑白 token。

## MyGo 约定

- 立即模式：元素只在当前构建帧有效，状态存在 `App`、`Handle` 或
  `ListState` 里，不要保存元素。
- 构建期间不要增删正在被列表构建的集合。需要变更时记录待办，用
  `c.Invalidate()` 在下一帧、列表构建之前处理（参考 `removeAt` / `reselect`）。
- 后台工作通过 `dispatch` / `Window.Update` 回到主线程；过期结果用代数
  丢弃（参考 `simGen`）。
- 视图测试用 `ui.NewTester`，无需打开窗口；布局与交互改动补充回归测试，
  必要时截图确认渲染结果。
- 更多 MyGo 生命周期、身份与线程细节见
  `.agents/skills/mygo-maintenance/SKILL.md`。

## 代码风格

- 注释用中文，解释原因而不是复述代码。
- 测试与实现同包；新增行为补对应回归测试。
- 保持改动范围聚焦，不顺手重构无关代码。
