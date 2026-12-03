# lmd

面向 macOS / Windows 的轻量本地 Markdown 原生编辑器，支持所见即所得排版、多标签、本地工作区导航、独立导出主题与自定义快捷键。

界面完全由 Go 与 [MyGo](https://github.com/egoist/mygo) 原生 GPU 绘制，不依赖 Electron 或 WebView（仅导出 PDF 时在不可见窗口临时借用系统网页引擎分页）。

> 本项目基于上游开源项目 [Leafmark](https://github.com/KevinXC5/leafmark)（MIT 许可证）定制开发：`main` 分支保持与上游同步，个人定制开发保留在 `dev` 分支。

## 主要功能

- **所见即所得与源码切换**：支持标题、列表、任务项、表格、引用、提示块、代码块、图片、脚注、常用 TeX 数学公式与 Mermaid 图表；可随时切到源码模式直接编辑 Markdown。
- **多标签与本地工作区**：支持打开本地文件夹浏览目录树、大纲跳转、自动保存与意外退出草稿恢复。
- **独立导出主题**：支持导出 HTML 与 PDF；导出主题与编辑器明暗主题解耦，提供 7 种内置风格、自定义主题（支持 JSON 导入/导出）、纸张/方向/边距/字号、自动目录与封面排版，以及浏览器一键预览。
- **可定制快捷键与命令面板**：内置常用文件、视图、导出与 Markdown 格式化快捷键，支持自定义录制、冲突检测、快捷键速查与原生命令面板。

## 基本用法

### 开发与构建

环境要求：Go 1.27.3+ 与 `make`（无需 Node.js）。

| 命令 | 说明 |
| --- | --- |
| `make dev` | 启动本地桌面开发应用 |
| `make build-local` | 构建当前系统与架构的独立应用（输出至 `build/`） |
| `make check` | 运行全部 Go 测试（含 `desktoptest` 界面装配测试） |
| `make check-release` | 运行竞态检测、`go vet` 与验证标签检查 |
| `make verify` | 启动真实原生窗口运行界面验收 |

### 常用快捷键

`Mod` 在 macOS 上为 `⌘`，在 Windows / Linux 上为 `Ctrl`，均可在「设置 → 快捷键」中查看与重新绑定。

| 操作 | 默认快捷键 |
| --- | --- |
| 新建 / 打开 / 保存 / 另存为 / 关闭标签 | `Mod+N` / `Mod+O` / `Mod+S` / `Mod+Shift+S` / `Mod+W` |
| 查找 / 查找替换 | `Mod+F` / `Mod+Shift+H` |
| 撤销 / 重做 | `Mod+Z` / `Mod+Shift+Z` |
| 加粗 / 斜体 / 删除线 / 行内代码 | `Mod+B` / `Mod+I` / `Mod+Shift+X` / `Mod+Shift+E` |
| 一至三级标题 | `Mod+Alt+1` / `Mod+Alt+2` / `Mod+Alt+3` |
| 引用 / 代码块 / 链接 / 图片 | `Mod+Shift+.` / `Mod+Alt+C` / `Mod+K` / `Mod+Alt+I` |
| 切换源码模式 / 专注模式 | `Mod+Shift+R` / `Mod+Shift+F` |
| 增大 / 减小 / 恢复默认字号 | `Mod+=` / `Mod+-` / `Mod+0` |
| 导出 HTML / 导出 PDF | `Mod+Alt+E` / `Mod+Alt+P` |
| 命令面板 / 快捷键速查 / 设置 | `Mod+Shift+P` / `Mod+/` / `Mod+,` |

### 导出文档

通过窗口右上角导出按钮、`⋯ → 导出`、命令面板或快捷键导出 HTML 与 PDF；可在「设置 → 导出」或导出弹窗中独立配置内置/自定义导出主题（支持 JSON 导入导出）、纸张尺寸（A4 / A5 / Letter）、页面方向、页边距、导出字号、自动目录、首页封面、页眉页脚与页码，并支持一键在默认浏览器中预览导出效果。

## 致谢与许可证

- 上游项目：[KevinXC5/leafmark](https://github.com/KevinXC5/leafmark)
- 许可证：遵循 [MIT 许可证](LICENSE)，第三方依赖与字体声明见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。
