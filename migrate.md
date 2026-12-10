# MyGo 0.x → v1.0.0-beta.9 迁移工作流

你是 Claude Code。本仓库是一个 Go + MyGo 桌面应用（无前端，窗口内容由 MyGo 绘制）。
任务：把它从 MyGo 0.x 即时模式（immediate mode）迁移到 v1.0.0-beta.9 保留模式
（retained mode），遵循迁移指南：https://mygo.run/zh/docs/ui/migration

## 铁律

- 用中文回复；代码标识符、命令、API 名称保持原样。
- 只有用户明确说"提交"才 commit，说"推送"才 push；不主动合并分支。
- 不读写本仓库以外的其他仓库。需要参考实现时，读 Go module cache 中
  github.com/egoist/mygo@v1.0.0-beta.9 自带的 examples/（尤其 examples/gallery），
  不要拿旧版 kero 等 0.x 项目当参考。
- 每阶段结束后运行验证命令，并如实汇报结果（失败就贴输出，不粉饰）。
- 改动尽量小步、可回退；大函数整段改写时可用脚本读取-替换，避免 Edit 的
  Unicode（省略号/弯引号）匹配失败。

## 阶段 0：基线

1. 读 CLAUDE.md，确认项目命令（build/test/vet/截图测试）。
2. 记录当前分支与提交：git status、git log -1 --oneline。
3. 运行基线：go build ./...、go test ./...、go vet ./...，记录已知失败。
4. 定位模块源码：go list -m -f '{{.Dir}}' github.com/egoist/mygo
   后续所有 API 事实以该目录源码为准。

## 阶段 1：分支与升级

1. 新建分支：git checkout -b mygo-1.0-migration
2. 升级依赖：go get github.com/egoist/mygo@v1.0.0-beta.9 && go mod tidy
3. 先跑 go build ./... 收集第一轮错误（预期几十到上百个），不要慌。

## 阶段 2：机械迁移

若工具可用，运行：go tool mygo migrate-ui -write
- 它只做机械改写并留下 TODO(mygo 1.0) 注释，不要期待它直接得到可编译的 1.0 代码。
- 跑完必须 review diff（git diff），再进入人工修复。
- 工具不可用或项目已回退过 1.0 尝试时，直接进入阶段 3。

## 阶段 3：编译修复（API 对照）

按错误逐类修复，常见对照：

- 视图签名：func (a *app) view(c *ui.Context) → func (a *app) view()
  所有 helper 去掉 c *ui.Context 参数；c := ui.Current() 在函数内取。
- 状态：普通字段改为信号 *ui.Signal[T]（ui.NewSignal(初值)）。
  事件轮询 .Clicked()/.Changed()/.Hovered() → 用 .OnClick/.OnChange 处理器 Set 信号。
- 文本：ui.Text(v) 支持 string/Signal/ func() string 绑定形式；ui.Textf 同理。
- 输入：func TextInput(value *Signal[string]) *TextInputElement；
  .Placeholder(...).OnChange(fn).OnSubmit(fn).AutoFocus()；错误用
  .Error(signal *Signal[string])，包在 ui.Field("标签", func(){ ... }) 里。
- 选择器：ui.SelectBase(selected *Signal[T]) *SelectParts[T]，
  .Trigger、.Popup(func(panel ui.Element))、.Item(value)、.OnChange(fn)。
- 条件与动态：ui.Show(cond, thenFn, otherwiseFn...)、
  ui.Dynamic(func(){...})、ui.For(...)。这是 1.0 的核心，见阶段 4。
- 列表：ui.List(items, key func(T) K, row func(T, ui.ListRow))。
  .Select(selectedSignal)、.OnActivate(fn)（双击/回车触发）、.RowHeight(...)。
- 对话框：ui.DialogBase(open *Signal[bool], func(back, panel ui.Element))。
- 样式：从链式 .Width().Height().Padding() 改为
  style.Width(...)、style.Height(...)、style.Padding(...)、style.Background(...)、
  style.Align(...) 等属性；主题相关用 style 包与 ui.Theme。
- 剪贴板：c.Services().WriteClipboard(x) → ui.Current().WriteClipboard(x)。
- 主题：paletteFor() 内读主题处包 ui.Untrack，避免视图主体一次性读取告警。

## 阶段 4：响应式改造（重点，决定 UI 是否"活"）

1. 主视图：把读取信号的主内容包进 ui.Dynamic(func(){ ... })。
   保证 Dynamic 内确实读到：selected、sideHidden、split、query、sort 等信号；
   Dynamic 只会在其内部读到的信号变化时重跑。
2. 侧边栏：列表+页脚再包一层嵌套 ui.Dynamic：
   vis := a.visible(); query := a.query.Get(); a.sort.Get()
   （a.sort.Get() 作为语句即可，用于注册依赖）；页脚用 query 变量渲染。
3. 纯逻辑函数（如 visible()）里的信号读取改 .Peek()，由视图层 Dynamic 负责订阅，
   这样既保持响应式又不触发 vet 诊断。
4. 拖拽分栏：resizeHandle 用
   .Draggable(offsetSignal, ui.DraggableOptions{
       Axis: style.Horizontal,
       OnSettle: func(at ui.Point){ a.split.Set(min(max(a.split.Get()+at.X, minW), maxW)) },
   })
5. 列表行：单击只设置 selected；双击/回车打开编辑器放到
   ui.List(...).Select(a.selected).OnActivate(func(item T){ a.beginEdit(item) })，
   不要把 beginEdit 塞进行的 OnClick，否则单击就会弹编辑器盖住卡片。
6. 弹窗：DialogBase 直接绑定应用信号（a.editorOpen / a.confirming），
   不要用局部 open 信号 + 末尾 if !open.Get() 清理——Show 的 then 只跑一次，
   那段清理永远不会再执行；按钮直接 Set 应用信号关闭。
7. Toast：在 OnClick 处理器里直接 c.Toast(msg)；
   不要只写 a.pendingToast = msg 然后指望视图重跑（保留模式不会自动重跑）。
8. 卡片淡入：不要在视图主体用 c.Now() 计算 Opacity(fade)。
   视图只构建一次，fade 会永久停在 0 导致内容不可见；
   要么去掉透明度动画，要么用 1.0 的动画机制实现。
9. 主题：主题读取（c.Theme()）在视图主体中包 ui.Untrack；
   若需要在运行时切换明暗，用信号/窗口机制驱动重建。

## 阶段 5：消除 go tool mygo vet 诊断

反复运行：go tool mygo vet .

常见诊断与修法：
- "reads a signal in a view's body ... give the property the signal or ... Peek"
  → 该读取放进 ui.Dynamic 闭包，或改为 .Peek() 并由外层 Dynamic 订阅。
- "c.Theme() reads a value ... never followed"
  → ui.Untrack(func() bool { return ui.Current().Theme().Dark })
    或 t := *ui.Untrack(c.Theme)。
- "writes a signal in a view's body"
  → 把写操作移到事件处理器/OnClick 闭包内。
- row.Selected() 在行构建器里直接读取
  → selected := ui.Untrack(func() bool { return row.Selected() })。
- 目标：诊断数降为 0。每修一类就跑一次测试，防止破坏已有响应式。

## 阶段 6：测试与断言

1. 先让测试编译通过：
   - &app{} → newApp()；访问信号加 .Get()/.Set(...)。
   - 拖拽 API：PressButton / MoveTo / ReleaseButton（参数用 ui.Point、float32）。
   - 截图 tester：ui.NewTester(a.view, float32(w), float32(h))。
2. 修正 UI 期望：
   - 搜索框等控件需要可见 label：ui.SearchField(sig).Placeholder(...).Label("搜索联系人")。
   - 单击选中、双击编辑的行为要与测试一致（见阶段 4.5）。
3. 在每个 ui.NewTester 之后加：defer noUntracked(t, tt)，并实现：

   func noUntracked(t *testing.T, tt *ui.Tester) {
       t.Helper()
       if u := tt.Untracked(); len(u) > 0 { t.Errorf("signals read once: %v", u) }
       if s := tt.StaticEffects(); len(s) > 0 { t.Errorf("static effects: %v", s) }
       if w := tt.OwnedWrites(); len(w) > 0 { t.Errorf("owned writes: %v", w) }
   }

4. 逐个修复失败测试；涉及搜索、排序、侧栏开关、删除确认、复制字段、
   社交平台联动、截图等场景时，优先修 UI 行为而不是改测试预期。

## 最终验收（全部满足才可宣布完成）

- go build ./... 通过
- go test ./... 通过（建议 -count=3 防偶发）
- go vet ./... 无输出
- go tool mygo vet . 为 0 个问题
- gofmt -l . 干净
- 若项目有截图测试（如 KYARA_SCREENSHOT）：浅色/暗色/侧栏隐藏/编辑器
  各渲染一次并目检
- 清理构建产物（如 go build ./... 生成的与包同名的二进制），git status 干净
- 汇报：改动文件、各命令结果、剩余 TODO 与已知非阻塞问题

## 常见坑速查

- go build ./... 会在仓库根生成与包同名的二进制，记得 rm。
- ui.Show 只跟踪条件信号；then 里的其他信号读取不会触发重建，
  需要放进嵌套 ui.Dynamic。
- .Children(func(){...}) 里的直接 Get 会被 vet 标记为视图主体读取；
  优先用绑定形式（Text(func() string {...})）或包 Dynamic。
- 改用 Peek 前先确认还有别的跟踪读取，否则会丢失响应式。
- DialogBase 的局部 open 信号不会驱动应用信号更新，直接绑定应用信号。
- 保留模式下视图只跑一次：所有"延迟到下次重绘"的写法（pendingToast、
  local open、c.Now() 动画）都要改成信号或处理器内直接执行。
- 迁移工具留下的 TODO(mygo 1.0) 中，样式颜色类注释多半是误报（静态调色板），
  不影响编译与 vet；不要为了删注释大改代码。

## 汇报格式

每个阶段结束输出：
1. 本阶段做了什么（文件级）
2. 验证命令与结果（build/test/vet/mygovet/gofmt）
3. 剩余问题与下一步
最后给出迁移完成结论，并在用户说"提交"后按 Conventional Commits 提交。
