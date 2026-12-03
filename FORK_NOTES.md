# lmd Fork 维护说明

`lmd` 基于上游开源项目 [Leafmark](https://github.com/KevinXC5/leafmark)（MIT 许可证）派生维护。

## 分支策略

- `main`：保持与上游仓库一致，不直接提交定制功能。
- `dev`：日常定制开发分支，所有 `lmd` 专属功能与品牌调整均保留在此分支。

## 与上游的核心差异

### 1. 品牌与界面精简
- 应用名与标识替换为 `lmd`（`mygo.json` 配置 `name: "lmd"`、`identifier: "tech.lury.lmd"`，自动更新源指向 `lurenyang418/lmd` 独立公钥；`.github/workflows/release.yml` 改为从 `origin/dev` 校验发布；Go module 路径保留 `leafmark` 以降低上游合并冲突）。
- 替换应用图标为暖纸 + `M↓` 书签风格的 [resources/icon.png](resources/icon.png)。
- 侧栏大纲由“叶脉曲线 + 线描叶子”改造为紧凑的**极简垂直导轨大纲**。
- 右上角标题栏新增独立的**导出图标下拉按钮**，精简导出菜单并移除「导出 Markdown 副本…」入口。

### 2. 文档导出主题系统（`internal/exporttheme`）
- **主题解耦**：导出样式不再绑定编辑器明暗模式，内置 7 种选项：`默认暖纸`、`跟随应用`、`技术文档`、`学术出版`、`商务报告`、`杂志随笔`、`极简打印`。
- **自定义主题与导入/导出**：支持新建、编辑、删除与 JSON 导入/导出，独立保存在配置目录 `export-themes.json`（不破坏 `nativeSettings` 的值可比较约束）。
- **页面与文档结构**：支持 A4 / A5 / Letter、纵向/横向、紧凑/标准/宽裕边距、导出字号（联动数学公式字号与 Mermaid 限宽）、单色灰度 Mermaid 图表、自动生成目录（TOC）、首页封面页与 `@page` 页眉/页脚/页码。
- **无 WebView 预览**：提供原生缩略预览卡与「在浏览器中预览」（复用正式离线 HTML）。
- **多格式抽象**：`internal/exporttheme/format.go` 预留格式无关的 `StyleTokens` 与 `Exporter` 接口，便于未来接入 DOCX 等格式。

### 3. 快捷键体系与命令面板
- 扩展快捷键至 28 项（含一至三级标题、删除线、行内代码、引用、代码块、图片、查找替换、专注模式、字号增减/重置、导出 HTML/PDF、快捷键速查 `Mod-/`、命令面板 `Mod-Shift-P`）。
- 修正 `validateShortcut` 对 `Mod+Shift/Alt` 安全组合的过度拦截，补齐 `minus` 键支持，增加快捷键分类、作用域及模态框/源码模式隔离。
- 升级「设置 → 快捷键」为分组可搜索列表，并新增动态生成的快捷键速查弹窗与原生命令面板（[internal/desktop/native_palette.go](internal/desktop/native_palette.go)）。

## 新增与修改的核心文件

- **新增模块/文件**：
  - `internal/exporttheme/`（`theme.go`、`presets.go`、`css.go`、`custom.go`、`toc.go`、`format.go`、`theme_test.go`）
  - `internal/desktop/native_export_ui.go`
  - `internal/desktop/native_palette.go`
  - `internal/desktop/native_p0_test.go`、`internal/desktop/native_p2_test.go`
- **主要修改的上游文件**：
  - `mygo.json`、`resources/icon.png`、`README.md`、`THIRD_PARTY_NOTICES.md`、`Makefile`
  - `internal/diagram/paint.go`、`internal/diagram/draw.go`（增加 `Monochrome` 单色打印色板）
  - `internal/desktop/native_app.go`、`native_features.go`、`native_lifecycle.go`、`native_recovery.go`、`native_settings.go`、`native_shortcuts.go`、`native_visual.go`
  - `internal/desktop/verification_enabled.go` 及对应测试文件

## 对上游 `AGENTS.md` 默认约定的例外项

1. 开发与提交固定在 `dev` 分支，`main` 保留上游基线。
2. 仅限**导出文档主题**允许纯白打印、商务蓝灰等非暖纸配色；编辑器原生界面仍严格遵循暖纸/暖灰设计规则与 No WebView 原则。
3. 维护本 `FORK_NOTES.md` 记录与上游的最终态差异。

## 同步上游时的重点检查项

1. `internal/desktop/native_shortcuts.go`：`validateShortcut` 保留键规则、新增动作与 `native_settings_test.go` 保留空闲组合的兼容性。
2. `internal/desktop/native_features.go`：导出 HTML/PDF 流程与上游对 `richtext` / `mathlayout` / `diagram` 渲染器签名的变更。
3. `internal/desktop/native_settings.go` 与 `native_visual.go`：设置页 5 分类布局、极简导轨大纲与右上角导出按钮的合并冲突。
4. `mygo.json`：防止误合回上游 `name`、`identifier` 与 `updates` 公钥配置。
