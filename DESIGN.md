# GoTerm 设计文档

纯 Go 桌面终端应用：**nsgo（UI 引擎）+ vtcore（VT 核心）**。
类 tmux 的分屏/标签/会话，内置常用 Agent（claude/codex/gemini…）的终端启动与聊天界面，完整的多语言与主题系统。

```
用户代码 ──▶ nsgo/core（信号、布局、Canvas）──▶ 平台原生视图（macOS/Windows/Linux）
                │
                └── vtcore（libghostty-vt 纯 Go 移植）── 屏幕状态/回滚/输入编码
```

## 1. 目标与非目标

**目标**

- G1 单一 Go 二进制、无 cgo、无动态库依赖（与 nsgo `base/terminal` 的 purego+libghostty-vt 方案的根本区别）
- G2 终端核心行为对齐 Ghostty：解析、scrollback、reflow、Kitty keyboard/graphics、OSC
- G3 tmux 式多路复用：tab、水平/垂直分屏、pane 焦点管理、前缀键命令模式
- G4 Agent 双模：① 在 pane 里以 TUI 方式启动 claude/codex/gemini 等；② 原生聊天界面（headless stream-json → 聊天气泡）
- G5 主题系统：内置多主题 + YAML 外置主题 + 跟随系统深浅色，运行时切换
- G6 多语言：ICU MessageFormat 目录（en/zh/zh-TW/ja…），运行时切换
- G7 可扩展性：注册表模式贯穿（主题/Agent/命令/按键绑定），会话与视图解耦，事件钩子外露

**非目标（当前版本）**

- 真·tmux detach（进程脱离 GUI 存活的守护进程架构）— 见 §10 路线图
- 移动端（iOS 禁止子进程；Android/web 输入能力受限）— 架构不排斥，但本轮只交付桌面
- 远程会话（SSH）— vtcore 不管网络；预留 `Session.Conn` 形态，后置

## 2. 分层架构

```
┌─────────────────────────── main.go / app.go ────────────────────────────┐
│  nsgo.Run(Root)：窗口、字体、主题信号、语言信号、全局按键                  │
├──────────────────────────── shell（界面壳）─────────────────────────────┤
│  tab 栏 · pane 树布局 · 状态栏 · 命令面板 · agent 启动栏 · 聊天视图        │
├──────────────┬──────────────────────┬───────────────────────────────────┤
│ internal/pane│   internal/view      │  internal/agent                   │
│ pane 二叉树  │   Canvas 渲染器      │  Agent 注册表/启动器/聊天适配器    │
│ tab/焦点/前缀│   sink 输入/滚动     │                                   │
├──────────────┴──────────────────────┴───────────────────────────────────┤
│ internal/term：Session = PTY + vtcore.Terminal + 互斥锁 + 修订号信号      │
├─────────────────────────────────────────────────────────────────────────┤
│ internal/pty：纯 Go 伪终端（darwin/linux: /dev/ptmx；windows: ConPTY）    │
├─────────────────────────────────────────────────────────────────────────┤
│ internal/theme · internal/i18nkit · internal/config（横切：注册表+加载）  │
└─────────────────────────────────────────────────────────────────────────┘
```

依赖方向自上而下；`view` 不认识 `pane`，`pane` 不认识具体 UI 细节之外的 shell；
所有跨包状态走信号（`core.Signal`）或接口，禁止全局可变单例（注册表除外，见 §8）。

## 3. 数据流（一个 pane 的生命周期）

```
                 ┌──────────── Session（mutex 保护，非并发安全包装）────────────┐
程序输出 ──PTY──▶│ reader goroutine: t.Write(buf)  → rev++ → cx.Post(bump)     │
                 │ Events.Reply ──────────────────▶ pty.Write（查询应答）       │
                 │ Title/Pwd/Bell/Progress ───────▶ 回调（壳层信号）            │
用户键盘 ────────▶│ Session.SendKey(k): t.AppendKey → writeCh → pty             │
用户粘贴 ────────▶│ t.Paste（bracketed 由 vtcore 按程序模式决定）                 │
窗口 resize ────▶│ Session.Resize(cols,rows,cellW,cellH) → t.Resize + TIOCSWINSZ│
滚动 ───────────▶│ t.Scroll(n) / t.ScrollTop() …（锁内）                        │
                 └─────────────────────────────────────────────────────────────┘
                                        │ rev 信号触发 Canvas 重画
绘制 ◀── Canvas.Draw(d, size) ◀─────────┘
   锁内: rs.Update(t)（增量脏行）→ 背景span → 选区 → 文本run → 装饰 → 光标 → IME
```

要点：

- **vtcore 非并发安全**：`Session.mu` 覆盖全部 `t.*` 调用与 RenderState 读取；`Events` 在锁内回调，回调里禁止再进 `t.Write/Resize`（vtcore 会 panic）。
- **修订号（rev）**：输出到达后 `cx.Post` 递增信号；Canvas.Draw 读它（`d` 里读信号）→ 触发重画。这是 nsgo 官方终端的同款手法。
- **写队列**：输入写走独立 goroutine（带缓冲 channel），保证程序不读时 reader 的 Reply 永不阻塞。

## 4. 渲染器（internal/view）

对齐 nsgo `base/terminal/view.go` 的已验证手法：

- 单元格尺寸：`cellW = MeasureText("M"×16)/16`，`cellH = ceil(max(LineHeight, Ascent+Descent))`；基线垂直居中。
- 字体：`core.Font{Family: FontMonospace}`，Bold/Italic 由 Style 决定；用户可配 font size / 自定义字体（`nsgo.Fonts`）。
- 绘制顺序：整屏背景 → 每行：背景 span 合并 → 选区高亮 → 文本（**同风格 ASCII 连成 run，非 ASCII 逐 cell 独立绘制**，避免回退字体宽度漂移）→ 下划线/删除线/上划线 → 光标（有焦点实心、无焦点空心、bar/underline 形状）→ IME 组合串画在光标处。
- 颜色解析：vtcore `Color{Kind: Default|Palette|RGB}` → 主题 palette[256]（16 色 + 6×6×6 立方 + 灰阶）→ `core.RGB`；Inverse/Faint/Invisible 在解析层处理。
- 脏行：`RenderState.Dirty/Row.Dirty` 用于跳过未变行（首版先整画，增量在帧内过滤）。
- 性能预算：1080p 下 ~200×50 = 万级 cell，每帧仅画脏行；同色 run 合并后 FillText 调用数百次量级。

## 5. 输入（键盘/IME/鼠标/滚动）

- **主路径**：焦点在 pane 上，`OnKeyDown` → `term.SendKey(KeyEvent{Key, Mods, UTF8})`；`vtcore.AppendKey` 按程序协商协议（legacy/modifyOtherKeys/Kitty）编码。
- **IME/中文**：nsgo core 无原始按键事件流，必须使用官方终端同款 **隐形 Input sink**：1pt 宽透明 `core.Input` 绝对定位在光标处；`OnPaste`→`t.Paste`，`OnChange`→与已发送文本 diff（退格+输入），组合中（`OnCompositionChange`）不发送、组合串由画布画在光标下。
- **修饰键绑定**：sink 持焦时用 `KeyAlways` 绑定"不产生文本"的键（Enter/Esc/方向/F1-12）+ Ctrl/Alt 组合，编码为 KeyEvent 发给 vtcore，而不是让它们进 sink。
- **鼠标**：`OnPressDown/Move/Up` → cell 坐标 → `vtcore.MouseEvent`（程序开了鼠标上报则转发，否则用于本地选区/点击聚焦）；`AppendMouse` 按 xterm/Kitty 鼠标协议编码。
- **滚动**：画布外套竖向 `Scroll`（内容高 = 视口 + scrollback 行数）；滚轮→`t.Scroll(±n)`；输出到达时贴底跟随（`Ref.ScrollTo`，忽略自身回报与过期回报）。
- **macOS Option**：默认组合字符，`Keyboard{MacOS:true, OptionAsAlt}` 传给 AppendKey；配置可切换 OptionAsAlt。

## 6. tmux 式多路复用（internal/pane）

- **结构**：每 tab 一棵二叉树。`leaf{session}` 或 `split{axis H|V, ratio, a, b}`。布局 = 递归 flex；焦点 = 树中标记的 leaf，方向键在树上寻邻（同轴跨 split）。
- **前缀键**：`Ctrl+B` 进入 1 秒命令窗（状态栏提示），单键命令：`c` 新 tab、`%` 右分屏、`"` 下分屏、`方向键` 移焦点、`x` 关 pane、`z` zoom、`[1-9]` 切 tab、`d` detach（关闭）。前缀键可配置。
- **resize**：布局变化 → 叶子 view 尺寸变化 → Canvas.OnLayout 计算新 cols/rows → `Session.Resize`（去抖：同一帧合并）。
- **生命周期**：关 pane = `Session.Close()`（挂断进程组 → 250ms SIGTERM → 再 250ms SIGKILL；Windows 关 ConPTY）。空树自动关 tab。
- **会话持久化**（app 内）：vtcore 二进制快照 `EncodeSnapshot`（支持增量）；`detach`/退出时序列化到 `~/.local/state/goterm/sessions/`，启动时可选恢复。真 detach 见 §10。

## 7. 主题系统（internal/theme）

```go
type Theme struct {
    Name       string
    Dark       bool                  // 深浅归类，供跟随系统切换
    Foreground, Background     core.Color
    Cursor, CursorText         core.Color
    Selection, SelectionText   core.Color
    Palette      [16]core.Color     // 程序 16 色
    Accent, AccentText         core.Color  // 壳层 UI（tab/状态栏/按钮）
    FontSize     float32            // 0 = 继承全局
}
```

- **三层来源，优先级递增**：① 内置（embed `themes/*.yaml`：one-dark、tokyonight、catppuccin-mocha、gruvbox、light 等）② 用户目录 `~/.config/goterm/themes/*.yaml` ③ `config.yaml` 指定名称。
- **运行时切换**：`theme.Current` 为信号；切换 = Set 新主题 → 所有 view 的 `StyleFunc`/Draw 读它自动重画。跟随系统 = `cx.Env().Dark()` 变化时选对应 Dark 标记的主题。
- **透传给程序**：主题的 fg/bg/cursor 写入 `vtcore.Options.Colors`（程序 OSC 10/11 查询与默认色一致）；OSC 4 动态改色经 `Events` 回调反向更新 palette 信号。
- **YAML 格式**（对齐 Ghostty 主题文件字段，便于移植社区主题）：
  ```yaml
  name: tokyonight
  dark: true
  foreground: "c0caf5"
  background: "1a1b26"
  cursor: "c0caf5"
  selection-background: "33467c"
  palette: "0:#1d202f,1:#f7768e,…"   # 或 0..15 单列
  accent: "7aa2f7"
  ```

## 8. 多语言（internal/i18nkit + locales/）

- **消息目录**：`locales/en.yaml`（源语言）+ `locales/zh.yaml`、`zh-TW.yaml`、`ja.yaml`；ICU MessageFormat（复数/性别/选择器全支持）；`go tool nsgo i18n` 生成类型安全的目录代码。
- **运行时**：`i18n.Language(cx)` 默认跟随平台；壳层提供语言选择（写入 config）→ 通过 app 环境覆盖生效。缺失消息按 CLDR 父级回退（zh-TW→zh→en）。
- **硬规则**：所有 UI 文案必须过目录键，禁止字符串拼接出文案（vtcore 的 locales 化提示语同理——程序退出提示走目录）。
- **伪本地化**：`en-XA`/`ar-XB` 用于发版前布局体检（nsgo 内置）。

## 9. Agent 集成（internal/agent）

```go
type Agent struct {
    ID, Name string
    Detect   func() bool          // exec.LookPath 检测
    TUI      []string             // 交互模式 argv：如 {"claude"}
    Headless func(prompt string) []string  // 聊天模式 argv：如 {"claude","-p",prompt,"--output-format","stream-json"}
    Color    core.Color           // 启动栏徽标色
}

type Registry struct{ … Register/List/Detect … }   // 内置：claude, codex, gemini, aider, cursor-agent
```

- **终端模式**：选中 agent → 新 pane spawn `TUI argv`（零额外工作，vtcore 天然支持全功能 TUI）。
- **聊天模式**：`ChatSession` 接口，`Send(prompt) iter.Seq[ChatEvent]`；`ChatEvent{Kind: Delta|ToolUse|ToolResult|Done|Error, Text, …}`。首版适配 claude 的 `stream-json` NDJSON；codex `exec --json` 等逐个加。聊天视图 = 气泡列表 + 输入框 + 工具调用折叠卡，全部走信号。
- **扩展**：`Registry` 暴露 `Register`；config.yaml 可声明自定义 agent（argv 模板 + 协议类型），无需改代码。

## 10. 配置与扩展性（internal/config）

`~/.config/goterm/config.yaml`：

```yaml
theme: tokyonight        # 或 auto（跟随系统）
language: auto           # auto | en | zh …
font:
  size: 13
  family: ""             # 空 = 平台等宽
scrollback: 10000
shell: ""                # 空 = $SHELL
prefix: ctrl+b
agents:                  # 声明式扩展
  - id: myagent
    name: My Agent
    tui: [myagent, --tui]
    headless: [myagent, run, "--json"]
    protocol: stream-json # chat 适配协议
keybindings:             # 覆盖默认
  new-tab: ctrl+t
```

**扩展点清单**（全部注册表/接口化）：

| 扩展点 | 机制 |
|---|---|
| 主题 | `theme.Register` / YAML 目录热加载 |
| Agent | `agent.Registry.Register` / config 声明式 |
| 命令面板命令 | `cmd.Register(id, label, run)`；前缀键/快捷键都解析到命令表 |
| 按键绑定 | config 覆盖 → 命令表分发 |
| 会话宿主 | `term.Session` 只依赖 `pty.PTY` 接口；远程/本地/测试桩可插拔 |
| 事件钩子 | `Events`（Bell/Notification/Progress/Clipboard/Drop…）外露给壳层与未来插件 |

## 11. 里程碑（与实现顺序一致）

| # | 交付 | 验收 |
|---|---|---|
| M1 | 骨架 + pty + term 会话 | 单测：spawn `/bin/echo` 读回输出、resize 不崩 |
| M2 | Canvas 渲染器 + 输入路由 + sink | headless 测试：写 ANSI 文本→逐 cell 断言；`go tool nsgo dev` 跑真实 shell |
| M3 | tab/分屏/前缀键 | 键盘测试（nsgotest）：分屏、切换焦点、关 pane |
| M4 | 主题 + i18n | YAML 加载单测；中英切换断言 |
| M5 | Agent 注册表 + 终端启动 + 聊天视图 | LookPath 检测单测；聊天适配器 NDJSON 解析单测 |
| M6 | 整体打磨 | build 通过 + 全部测试绿 |

## 12. 风险与对策

| 风险 | 对策 |
|---|---|
| vtcore 无 release（钉 commit，API 会动） | go.mod pin；仓库自带 oracle 差分测试可复跑 |
| nsgo pre-release API 变动 | 本地 checkout `replace` 锁定 |
| Go 1.27.3 vs vtcore 要求 1.27.4 | GOTOOLCHAIN 自动下载（已验证，自动切 go1.27.4） |
| IME 中文输入 | 严格复刻官方 sink 模式；headless E2E 覆盖键入回环 |
| Windows ConPTY | 接口先行，darwin/linux 先落地，windows 用 nsgo 同款 x/sys 方案后补 |
| Canvas 渲染性能 | 同色 run 合并 + 脏行过滤；基准测试跟进 |

## 13. 实现偏差记录（与 §8/§11 的差异）

- **i18n**：M4 交付用 `internal/i18nkit`（嵌入 YAML + `{name}` 插值 + en 回退 + 运行时信号切换），未走 nsgo 的 `locales/ + go tool nsgo i18n` 生成链。接口形状一致（`T(lang, key, args...)`），后续可平滑替换为生成式目录以获得完整 ICU（复数/选择器）。
- **pane 渲染**：`pane.Tree` 不导出内部节点，渲染走 `Snapshot()` 不可变快照；壳层在 `core.Each`（标签行）/`core.Dynamic`（面板区）区域内重建 —— 静态 `Children` 切片在挂载时求值一次，这是 nsgo 区域模型的关键约束（踩过并已记录）。
- **滚动跟随/选区**：M2 简化版 —— 选区限活动屏（回滚内选区待 `Area` 全量支持）；滚动跟随实现了 viewport 行对齐 + 底部贴附。
- **PTY 关闭**：HUP→TERM→KILL 升级链只信号会话组（`-pid`）；枚举会话内全部进程组（nsgo 的 sysctl 方案）留作加固项。
- **macOS PTY ioctl 顺序**：必须 GRANT → UNLK → GNAME（漏 GRANT 会让 slave 打开 EPERM，且测试可能被静默 skip 掩盖 —— 测试已改为失败而非跳过）。


## 14. 二次审核记录

已修复：sessionExited 只扫第一个终端标签（僵尸面板）；渲染层主题色霸权（踩掉程序 OSC 10/11/4 自设配色，现完全信任 RenderColors，主题只经 SetColors 作默认值）；theme.Pick 显式名字现优先于深浅匹配；语言切换即时重建；聊天标签关闭取消运行中的 agent 进程（context）；chat 错误带 stderr 尾部；鼠标移动同步 surface 尺寸；debug 残留清理。
