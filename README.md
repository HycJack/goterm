# GoTerm

纯 Go 的桌面终端：**nsgo**（UI 引擎，原生视图）+ **vtcore**（Ghostty `libghostty-vt` 的纯 Go 移植）。
无 cgo、无动态库依赖，单一二进制。类 tmux 的标签与分屏，内置常用 Agent 的终端启动与聊天界面，多语言与主题系统。

```
nsgo (UI)  ──  Canvas 渲染  ◀── vtcore RenderState（脏行增量）
   ▲                              ▲
用户键盘/粘贴/鼠标            程序输出（PTY，纯 Go：ptmx/ConPTY）
```

## 快速开始

### 构建前置

nsgo 尚未发布带版本的模块（pre-release，无 tag），本仓库用 `replace` 指向本地 checkout，需要先取一份：

```sh
git clone https://github.com/nsgo-dev/nsgo ~/nsgo
go mod edit -replace github.com/nsgo-dev/nsgo=$HOME/nsgo
go mod tidy
```

需要 Go 1.27+（首次拉 `akazwz/vtcore` 时工具链会自动切到其要求的更高补丁版本）。

### 常用命令

```sh
go get -tool github.com/nsgo-dev/nsgo/cmd/nsgo   # 一次性
go tool nsgo dev .                                # 运行，保存即重载
go tool nsgo test .                               # 全部测试（headless，89 个）
go test ./... -race                               # 竞态检测
go tool nsgo build .                              # dist/ 下出包（app + dmg）
```

## 使用

打开应用即可直接打字 —— 第一个 pane 自动持有键盘。点任意终端面板也会把键盘交给它。

**tmux 式操作有两套入口：**

1. **工具栏按钮**（标签栏右侧，无需记键位）：

   | 按钮 | 作用 |
   |---|---|
   | `├` | 向右分屏 |
   | `┬` | 向下分屏 |
   | `⛶` | 放大/还原当前面板 |
   | `← → ↑ ↓` | 移动面板焦点 |
   | `✕` | 关闭当前面板 |
   | `+` | 新建标签 |

2. **前缀键**（状态栏左侧 `⌨ ctrl+b` 常驻提示；按下后芯片点亮 1 秒）：
   `c` 新标签 · `%` 右分屏 · `"` 下分屏 · `x` 关面板 · `&` 关标签 · `z` 放大 · 方向键移焦点 · `1-9` 切标签 · `Esc` 取消

## 功能

| 功能 | 说明 |
|---|---|
| 终端 | Ghostty 行为：解析、scrollback、reflow、Kitty keyboard/graphics、OSC 10/11/52、超链接 |
| 分屏 | 工具栏按钮 + `Ctrl+B` 前缀键（见上），焦点边框高亮 |
| 输入 | IME（隐形 sink）、粘贴（bracketed）、鼠标上报、双击选词、三击选行、`Shift+PgUp/Dn` 滚动 |
| Agent | 状态栏一键以 TUI 启动 claude/codex/gemini/aider/cursor-agent（检测 PATH）；`Chat` 按钮开聊天面板（headless stream-json → 气泡流） |
| 主题 | 内置 6 主题（one-dark/tokyonight/catppuccin-mocha/gruvbox-dark/github-light/solarized-light）；状态栏循环切换；`~/.config/goterm/themes/*.yaml` 外置（Ghostty 主题字段兼容）；程序 OSC 查询与主题一致 |
| 多语言 | 内置 en/zh（ICU 风格键 + `{name}` 插值），状态栏切换；缺失回退 en → 键 |
| 配置 | `~/.config/goterm/config.yaml`：主题/语言/字号/滚动/shell/前缀键/声明式 agent 扩展 |

## 结构

```
main.go · app.go · app_ui.go · app_chat.go   壳层：标签栏/面板区/状态栏/聊天
internal/pty      纯 Go 伪终端（darwin grant/unlock/name 序、会话挂断升级链）
internal/term     Session = PTY + vtcore + 锁 + 绘制钩子
internal/view     Canvas 渲染器、输入 sink（IME）、滚动、按键绑定、选区
internal/pane     面板二叉树（分屏/焦点寻邻/缩放/按会话关闭）
internal/theme    主题模型 + 注册表 + YAML 加载 + 256 色板 + vtcore 转换
internal/i18nkit  嵌入式语言目录 + 插值 + 回退
internal/agent    Agent 注册表（代码/配置扩展）+ headless 模板
internal/chat     聊天会话 + NDJSON 适配（claude stream-json 等）+ 纯文本回退
internal/config   ~/.config/goterm/config.yaml
```

设计文档：[DESIGN.md](DESIGN.md)（架构、数据流、扩展点、风险与路线图）。

## 测试

```sh
go test ./...       # 或 go tool nsgo test .
```

覆盖：PTY（echo/resize/关闭升级链）、会话（键入回环/退出通知/退出后安全）、按键映射、主题解析/256 色板/vtcore 转换、pane 树（分屏/焦点/关闭/几何）、i18n 目录/回退、chat NDJSON 解析，以及 headless 端到端：终端键入回显、壳层启动、主题/语言切换、Agent 面板 + 聊天全链路（真实 echo 子进程）。

## 平台

macOS（已验证）。Linux：同源代码路径（ptmx）。Windows：PTY 接口已留 ConPTY 位（`internal/pty/pty_windows.go`），按 nsgo `base/terminal/internal/pty` 的 x/sys 方案补齐即可。
