package main

import (
	"fmt"
	"log"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ownControls 表示由界面绘制窗口按钮，而不是交给系统标题栏。
var ownControls = runtime.GOOS != "darwin"

// gachaView 是抽卡页的视图状态。
type gachaView struct {
	page     *ui.Signal[int]    // 0 概览，1 记录
	chanType *ui.Signal[string] // 记录页选中的卡池频道
	filter   *ui.Signal[int]    // 记录页筛选：0 仅 S，1 S+A，2 全部
}

func newGachaView() gachaView {
	return gachaView{
		page:     ui.NewSignal(0),
		chanType: ui.NewSignal(""),
		filter:   ui.NewSignal(0),
	}
}

// app 是窗口展示的状态：当前选中的游戏、窗口本身和已读入的数据。
type app struct {
	version *ui.Signal[int] // 状态变化的版本号，驱动视图重建

	selected string
	win      *mygo.Window
	context  *ui.Context // 视图构建时的上下文，用于立即弹出结果消息

	settingsWin  *mygo.Window
	settingsPage string // 设置窗口当前页：general 或 about

	importing   bool             // 正在选择或写入导入文件
	refreshOpen *ui.Signal[bool] // 刷新遮罩：有游戏正在刷新时打开

	// 上次构建时的逻辑切换键。只有键变化（换游戏、换状态、换页）
	// 才播放进入动画；刷新进度之类的版本更新重建时不重播。
	lastBodyKey      string
	lastPageKey      string
	lastSettingsPage string

	dataRoot    string                      // 应用数据根目录，用于列出账号
	accountOpen map[string]*ui.Signal[bool] // 各游戏账号菜单是否展开

	genshin       *gachaData
	genshinErr    error
	genshinLoaded bool
	genshinView   gachaView

	genshinFetching bool   // 正在从游戏接口刷新
	genshinStatus   string // 刷新进度或结果

	starrail       *gachaData
	starrailErr    error
	starrailLoaded bool
	starrailView   gachaView

	starrailFetching bool   // 正在从游戏接口刷新
	starrailStatus   string // 刷新进度或结果

	zzz       *gachaData
	zzzErr    error
	zzzLoaded bool
	zzzView   gachaView

	zzzFetching bool   // 正在从游戏接口刷新
	zzzStatus   string // 刷新进度或结果
}

// newApp 返回默认选中第一款游戏的应用状态。
func newApp() *app {
	return &app{
		version:      ui.NewSignal(0),
		selected:     games[0].id,
		refreshOpen:  ui.NewSignal(false),
		genshinView:  newGachaView(),
		starrailView: newGachaView(),
		zzzView:      newGachaView(),
	}
}

// bump 告诉视图状态已经变化，需要重建读取状态的部分。
// 它只能在窗口线程（事件处理器或 a.publish）中调用。
func (a *app) bump() {
	if a.version != nil {
		a.version.Set(a.version.Peek() + 1)
	}
}

// current 返回当前选中的游戏；选中项无效时退回第一款游戏。
func (a *app) current() *game {
	for i := range games {
		if games[i].id == a.selected {
			return &games[i]
		}
	}
	return &games[0]
}

func (a *app) view() {
	c := ui.Current()
	a.context = c
	pal := paletteFor()
	applyTheme(pal)
	a.shortcuts()

	base, glow := backdrop(pal)
	c.Root().Style(ui.GradientFill(base))
	row := ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Stretch), ui.GradientFill(glow))
	row.Children(func() {
		// 视图只构建一次；状态变化通过 version 信号重建读取状态的
		// 这一部分，让保留模式的界面仍然跟随应用状态。
		ui.Dynamic(func() {
			a.version.Get()
			a.sidebar(pal)
		})
		a.content(pal)
		// toast 的 layer 在首帧就建立：viewport 是 layer 根下稳定的
		// Column，之后每条消息的出现才能触发 Enter 过渡。
		a.toastViewport()
		// 刷新遮罩是 DialogBase：backdrop 是 layer 根，panel 是它的
		// 直接子元素，Enter/Exit 与淡入淡出由框架保证。被点击或
		// Escape 关闭时，只要还有游戏在刷新就保持打开。
		ui.Watch(a.refreshOpen.Get, func(open, _ bool) {
			if !open && a.anyFetching() {
				a.refreshOpen.Set(true)
			}
		})
		ui.DialogBase(a.refreshOpen, func(backdrop, panel ui.Element) {
			a.refreshDialog(pal, backdrop, panel)
		})
	})
}

// showToast 立即显示一条导入或刷新结果。保留模式不能把消息留到
// 下次重建，调用方都在可以弹 toast 的线程上。
func (a *app) showToast(message string) {
	if message == "" || a.context == nil {
		return
	}
	a.context.Toast(message)
}

// toastViewport 把消息放在窗口底部居中。v1 的主题默认外观没有动画，
// 迁移后 toast 会直接出现和消失；这里给每条消息加上淡入淡出。
func (a *app) toastViewport() {
	ui.ToastViewportBase(func(v ui.Element) {
		// 只占底部一条，不铺满窗口：铺满会让 viewport 挡住整窗的
		// 点击。
		v.Style(
			style.Position(style.Absolute),
			style.Left(0), style.Right(0), style.Bottom(16),
			style.Padding(0, 16),
			style.Align(style.Center),
			style.Gap(8),
		)
	}, func(t ui.ToastParts) {
		a.toastRow(t)
	})
}

// toastRow 画一条 toast，外观与主题默认的一致，另加淡入淡出。
func (a *app) toastRow(t ui.ToastParts) {
	var errorLook style.Attr
	if t.Type == "error" {
		errorLook = style.Of(
			style.Background(style.Palette.Danger),
			style.TextColor(style.Palette.AccentText),
		)
	}
	t.Root.Style(
		style.Direction(style.Horizontal),
		style.Align(style.Center),
		style.Gap(12),
		style.Padding(8, 14),
		style.Radius(8),
		style.MaxWidth(480),
		style.Background(style.Palette.Inverse),
		style.TextColor(style.Palette.InverseText),
		style.Shadow(style.BoxShadow{Y: 4, Blur: 16, Color: style.RGBA(0, 0, 0, 0.2)}),
		errorLook,
		style.Enter(style.Opacity(0)),
		style.Exit(style.Opacity(0)),
		ui.Animate(&ui.Transition{Animation: fadeMotion, Opacity: true}),
	)
	t.Root.Children(func() {
		ui.Column().Style(style.Grow(1), style.Gap(2)).Children(func() {
			ui.Text(t.Title).Style(style.FontWeight(style.Medium))
			if t.Description != "" {
				ui.Text(t.Description).Style(style.Opacity(0.75))
			}
		})
		if t.Action != "" {
			b := t.ActionButton()
			b.Style(
				style.Padding(4, 10),
				style.Radius(6),
				style.Background(style.RGBA(255, 255, 255, 0.15)),
				style.BorderWidth(0.5),
				style.BorderColor(style.RGBA(255, 255, 255, 0.3)),
				style.TextColor(style.Palette.InverseText),
				style.Hover(style.Background(style.RGBA(255, 255, 255, 0.25))),
				style.Pressed(style.Background(style.RGBA(255, 255, 255, 0.3))),
			)
			b.Children(func() { ui.Text(t.Action) })
		}
	})
}

// shortcuts 让 Cmd/Ctrl+1、+2、+3 切换游戏，和 Kero 的会话快捷键一致。
func (a *app) shortcuts() {
	for i := range games {
		g := &games[i]
		ui.Shortcut(ui.Cmd, ui.Key1+ui.Key(i), func() {
			if a.selected != g.id {
				a.selected = g.id
				a.bump()
			}
		})
	}
	ui.Shortcut(ui.Cmd, ui.KeyComma, func() {
		a.openSettings()
	})
}

// sidebar 是透明的侧边栏：顶部品牌、游戏列表，底色由全窗渐变透出。
func (a *app) sidebar(pal *palette) {
	left := float32(16)
	if !ownControls {
		// 让开 macOS 的交通灯按钮。
		left = 80
	}
	ui.Column().Style(style.Width(268), style.NoShrink(true), style.Align(style.Stretch)).Children(func() {
		ui.Row().Style(style.Height(60), style.NoShrink(true), style.Padding(0, 12, 0, left), style.Gap(10), style.Align(style.Center)).DragWindow().Children(func() {
			alignIconText(ui.Image(appIcon).Style(style.Width(26), style.Height(26), style.NoShrink(true), style.Radius(6), style.BorderWidth(0.5), style.BorderColor(style.RGBA(255, 255, 255, 0.18))))
			ui.Column().Style(style.Gap(1)).Children(func() {
				ui.Text("Hoyo Gacha").Style(style.FontSize(13.5), style.FontWeight(650), style.LetterSpacing(-0.1), style.TextColor(pal.text), style.SingleLine(true))
				ui.Text("抽卡记录管理").Style(style.FontSize(11), style.TextColor(pal.textFaint), style.SingleLine(true))
			})
		})
		ui.Row().Style(style.Height(28), style.NoShrink(true), style.Margin(8, 0, 4, 0), style.Padding(0, 10, 0, 12), style.Align(style.Center)).Children(func() {
			ui.Text("游戏").Style(style.FontSize(12.5), style.FontWeight(600), style.TextColor(pal.textMuted), style.Grow(1))
			ui.Textf("%d", len(games)).Style(style.FontSize(12.5), style.TextColor(pal.textFaint), style.FontFeatures("tnum"))
		})
		ui.Column().Style(style.NoShrink(true), style.Padding(0, 10, 0, 10), style.Gap(1)).Children(func() {
			for i := range games {
				a.gameRow(pal, &games[i])
			}
		})
		ui.Spacer()
		// 侧边栏底部与 Kero 一样，放一个安静的工具按钮。
		ui.Row().Style(style.Height(36), style.NoShrink(true), style.Padding(0, 12, 4, 12), style.Gap(2), style.Align(style.Center)).DragWindow().Children(func() {
			iconButton("settings", settingsIcon, "设置", pal, a.openSettings)
		})
	})
}

// gameRow 是侧边栏里的一行游戏；选中时像 Kero 的列表一样抬起为白色卡片。
func (a *app) gameRow(pal *palette, g *game) {
	selected := a.selected == g.id
	bg, hover, pressed := style.Transparent, pal.rowHover, pal.rowPressed
	if selected {
		bg, hover, pressed = pal.rowSelected, pal.rowSelected, pal.rowSelectedPressed
	}
	fg := pal.text
	row := ui.ButtonBase().Key("game-"+g.id).Style(
		style.Height(38), style.NoShrink(true), style.Margin(0, 0, 1, 0),
		style.Padding(0, 10, 0, 12), style.Gap(10), style.Radius(8),
		style.Justify(style.Start), style.Align(style.Center),
		style.Background(bg),
		style.Hover(style.Background(hover)),
		style.Pressed(style.Background(pressed)),
		ui.Animate(&ui.Transition{Animation: colorMotion, Colors: true}),
	).Label(g.name)
	if selected {
		chosen(row, pal)
	}
	row.Children(func() {
		alignIconText(gameImage(g, 18, pal))
		ui.Text(g.name).Style(style.FontSize(13.5), style.FontWeight(500), style.TextColor(fg), style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))
	})
	row.OnClick(func() {
		if a.selected != g.id {
			a.selected = g.id
			a.bump()
		}
	})
}

// alignIconText 把图标下移 1 DIP，补偿字体行框中偏高的视觉中心，
// 让图标与同一行的文字在视觉上垂直居中。
func alignIconText(e ui.Element) ui.Element {
	return e.Style(style.Y(1))
}

// gameImage 显示游戏的官方图标，圆角与源图一致，并加一条发丝边，
// 让浅色图标在白色卡片上也有清晰轮廓。
func gameImage(g *game, size float32, pal *palette) ui.Element {
	border := style.RGBA(0, 0, 0, 0.10)
	if pal.dark {
		border = style.RGBA(255, 255, 255, 0.12)
	}
	return ui.Image(g.art).Style(
		style.Width(size), style.Height(size), style.NoShrink(true), style.Radius(size*0.22),
		style.BorderWidth(0.5), style.BorderColor(border),
	)
}

// content 是右侧的大卡片：顶部是当前游戏，主体是记录占位区。
// 卡片外壳和主体宿主在视图里只建一次，切换游戏时新内容进入的是
// 上一帧就存在的父节点，Enter 过渡才会播放。
func (a *app) content(pal *palette) {
	ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Padding(8)).Children(func() {
		card := ui.Column().Style(style.Grow(1), style.MinHeight(0), style.Radius(14), style.Background(pal.card), style.Overflow(style.Clip))
		paned(card, pal)
		card.Children(func() {
			ui.Dynamic(func() {
				a.version.Get()
				a.contentHeader(pal, a.current())
			})
			bodyHost := ui.Column().Style(style.Grow(1), style.MinHeight(0))
			bodyHost.Children(func() {
				ui.Dynamic(func() {
					a.version.Get()
					g := a.current()
					if g.body != nil {
						g.body(a, pal, g)
					} else {
						a.emptyBody(pal, g)
					}
				})
			})
		})
	})
}

// contentHeader 是卡片标题栏：当前游戏、账号菜单与窗口操作。
func (a *app) contentHeader(pal *palette, g *game) {
	// 没有记录时页面中央已有导入和刷新按钮，标题栏不再重复。
	noRecords := g.noRecords != nil && g.noRecords(a)
	ui.Row().Style(style.Height(44), style.NoShrink(true), style.Padding(0, 10, 0, 20), style.Gap(8), style.Align(style.Center)).DragWindow().Children(func() {
		alignIconText(gameImage(g, 18, pal))
		ui.Text(g.name).Style(style.FontSize(15), style.FontWeight(650), style.TextColor(pal.text), style.SingleLine(true)).
			ContentTransition(ui.ContentTransition{Animation: colorMotion})
		ui.Text("· "+g.tagline).Style(style.FontSize(12.5), style.TextColor(pal.textFaint), style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0)).
			ContentTransition(ui.ContentTransition{Animation: colorMotion})
		ui.Spacer()
		if g.data != nil {
			a.accountMenu(pal, g, g.data(a))
		}
		if !noRecords && g.load != nil && g.apply != nil {
			a.importButton(pal, g)
		}
		if !noRecords && g.refresh != nil && g.fetching != nil {
			_, fetching := g.fetching(a)
			a.refreshButton(pal, g.id+"-refresh", fetching, func() { g.refresh(a) })
		}
		a.windowControls(pal)
	})
}

// emptyBody 是还没有接入数据时的占位界面。
func (a *app) emptyBody(pal *palette, g *game) {
	ui.Column().Style(style.Grow(1), style.MinHeight(0), style.Align(style.Center), style.Justify(style.Center), style.Padding(24)).Children(func() {
		gameImage(g, 56, pal).Style(style.Margin(0, 0, 18, 0), style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 8, Spread: 0, Color: style.RGBA(0, 0, 0, 0.12)}))
		ui.Text("还没有抽卡记录").Style(style.FontSize(20), style.FontWeight(650), style.TextColor(pal.text), style.LetterSpacing(-0.2))
		ui.Text("导入该游戏的抽卡记录后，统计和保底进度会显示在这里。").
			Style(style.FontSize(13.5), style.TextColor(pal.textMuted), style.MaxWidth(380), style.TextAlign(style.Center), style.LineHeight(1.45), style.Margin(8, 0, 0, 0))
	})
}

// recentSCount 是“最近出金”显示的条数。
const recentSCount = 12

// gachaBody 按数据状态展示一款游戏的抽卡概览和记录。
func (a *app) gachaBody(pal *palette, g *game, d *gachaData, err error, loaded bool,
	view *gachaView, emptyTip string) {
	state := "loading"
	switch {
	case loaded && err != nil:
		state = "error"
	case loaded && (d == nil || d.TotalPulls == 0):
		state = "empty"
	case loaded:
		state = "ready"
	}
	bodyKey := g.id + "-" + state
	bodyEnter := bodyKey != a.lastBodyKey
	a.lastBodyKey = bodyKey
	contentSwap(bodyKey, bodyEnter, func() {
		switch state {
		case "loading":
			ui.Column().Style(style.Grow(1), style.MinHeight(0), style.Align(style.Center), style.Justify(style.Center), style.Gap(12)).Children(func() {
				ui.Spinner().Label("正在读取抽卡记录")
				ui.Textf("正在读取%s抽卡记录…", g.name).Style(style.FontSize(13), style.TextColor(pal.textMuted))
			})
		case "error":
			a.messageBody(pal, g, "无法读取"+g.name+"抽卡数据", err.Error(), nil)
		case "empty":
			actions := []messageAction{{
				key: "import-" + g.id, label: "导入记录", busyLabel: "导入中…",
				busy: a.importing, primary: true, onClick: func() { a.importGacha(g) },
			}}
			if g.refresh != nil && g.fetching != nil {
				_, fetching := g.fetching(a)
				actions = append(actions, messageAction{
					key: g.id + "-refresh-center", label: "刷新记录", busyLabel: "刷新中…",
					busy: fetching, onClick: func() { g.refresh(a) },
				})
			}
			a.messageBody(pal, g, "还没有抽卡记录", emptyTip, actions)
		default:
			ui.Column().Style(style.Grow(1), style.MinHeight(0)).Children(func() {
				ui.Row().Style(style.NoShrink(true), style.Padding(14, 28, 8, 28)).Children(func() {
					viewSwitch(pal, view.page)
				})
				// 概览与记录共用同一块区域，新页面从下方轻轻浮入，
				// 旧页面同一帧让位，不会留下两页文字叠加的鬼影。
				ui.Dynamic(func() {
					pageIndex := view.page.Get()
					pageKey := fmt.Sprintf("%s-page-%d", g.id, pageIndex)
					pageEnter := pageKey != a.lastPageKey
					a.lastPageKey = pageKey
					page := ui.Column().Key(pageKey).
						Style(style.Grow(1), style.MinHeight(0), style.MinWidth(0),
							swapEnter(pageEnter),
							ui.Animate(&ui.Transition{Animation: pageSpring, Pose: true, Opacity: true}))
					page.Children(func() {
						if pageIndex == 1 {
							a.gachaRecords(pal, g, d, view)
						} else {
							a.gachaOverview(pal, g, d)
						}
					})
				})
			})
		}
	})
}

// headerButton 是标题栏里的安静按钮。
func (a *app) headerButton(pal *palette, key, label, busyLabel string, busy bool, action func()) {
	text := label
	if busy {
		text = busyLabel
	}
	bg, fg := pal.chip, pal.textMuted
	if busy {
		fg = pal.textFaint
	}
	b := ui.ButtonBase().Key(key).Style(
		style.Height(24), style.NoShrink(true), style.Padding(0, 10), style.Radius(6), style.Align(style.Center),
		style.Background(bg),
		style.Hover(style.Background(pal.rowHover)),
		style.Pressed(style.Background(pal.rowPressed)),
		ui.Animate(&ui.Transition{Animation: colorMotion, Colors: true}),
	).Label(text).Disabled(busy)
	b = pressScale(b, busy, 0.97)
	b.Children(func() {
		ui.Text(text).Style(style.FontSize(12), style.FontWeight(500), style.TextColor(fg), style.SingleLine(true))
	})
	b.OnClick(func() {
		action()
	})
}

// refreshButton 重新从游戏日志抓取抽卡记录；抓取期间禁用。
func (a *app) refreshButton(pal *palette, key string, fetching bool, refresh func()) {
	a.headerButton(pal, key, "刷新", "刷新中…", fetching, refresh)
}

// importButton 从 gacha-list-*.json 导入当前游戏的抽卡记录。
func (a *app) importButton(pal *palette, g *game) {
	a.headerButton(pal, g.id+"-import", "导入", "导入中…", a.importing, func() {
		a.importGacha(g)
	})
}

// refreshStatus 返回正在进行的刷新状态；没有刷新时 ok 为 false。
func (a *app) refreshStatus() (string, bool) {
	for i := range games {
		if games[i].fetching == nil {
			continue
		}
		if status, ok := games[i].fetching(a); ok {
			return status, true
		}
	}
	return "", false
}

// anyFetching 报告是否有游戏正在刷新。
func (a *app) anyFetching() bool {
	for i := range games {
		if games[i].fetching == nil {
			continue
		}
		if _, ok := games[i].fetching(a); ok {
			return true
		}
	}
	return false
}

// syncRefreshOpen 让刷新遮罩跟随是否有游戏正在刷新。
func (a *app) syncRefreshOpen() {
	if a.refreshOpen != nil {
		a.refreshOpen.Set(a.anyFetching())
	}
}

// refreshDialog 在刷新期间盖住窗口，显示旋转动画和当前进度。
// DialogBase 的 backdrop 是 layer 根、panel 是它的直接子元素，
// 因此 panel 的 Enter/Exit 从上一帧就存在的父节点播放。
func (a *app) refreshDialog(pal *palette, backdrop, panel ui.Element) {
	backdrop.Style(style.Background(style.RGBA(0, 0, 0, 0.32)))
	border := style.RGBA(0, 0, 0, 0.06)
	if pal.dark {
		border = style.RGBA(255, 255, 255, 0.10)
	}
	panel.Label("正在刷新抽卡记录").Style(
		style.Width(360), style.Padding(18, 20), style.Gap(14), style.Radius(14),
		style.Background(pal.card),
		style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 36, Spread: 0, Color: style.RGBA(0, 0, 0, 0.28)}),
		style.BorderWidth(0.5), style.BorderColor(border),
		style.Enter(style.Opacity(0), style.Y(8), style.Scale(0.96)),
		style.Exit(style.Opacity(0), style.Y(4), style.Scale(0.98)),
		ui.Animate(&ui.Transition{Animation: pageSpring, Pose: true, Opacity: true}),
	)
	panel.Children(func() {
		ui.Dynamic(func() {
			a.version.Get()
			status, _ := a.refreshStatus()
			ui.Row().Style(style.Gap(14), style.Align(style.Center)).Children(func() {
				ui.Spinner().Style(style.Width(26), style.Height(26), style.NoShrink(true), style.TextColor(pal.accent)).
					Label("正在刷新抽卡记录")
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(3)).Children(func() {
					ui.Text("正在刷新抽卡记录").Style(style.FontSize(14), style.FontWeight(650), style.TextColor(pal.text), style.SingleLine(true))
					ui.Text(status).Style(style.FontSize(12.5), style.TextColor(pal.textMuted), style.SingleLine(true), style.Ellipsis("…"))
				})
			})
		})
	})
}

// publish 把后台结果交给界面线程；没有窗口时（测试）直接执行。
func (a *app) publish(fn func()) {
	if a.win != nil {
		a.win.Update(fn)
		return
	}
	fn()
}

// segmented 是一组分段选择按钮。选中状态随信号重建，键盘与指针
// 的选择都由 SegmentedBase 自己处理。
func segmented(pal *palette, sel *ui.Signal[int], label string, labels []string) {
	ui.Dynamic(func() {
		on := sel.Get()
		parts := ui.SegmentedBase(sel)
		shadow := style.RGBA(0, 0, 0, 0.045)
		if pal.dark {
			shadow = style.RGBA(0, 0, 0, 0.35)
		}
		parts.Group.Style(
			style.Padding(2), style.Radius(9), style.Background(pal.chip),
			style.Shadow(style.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 0.5, Color: shadow, Inset: true}),
		).Label(label)
		parts.Group.Children(func() {
			for i, text := range labels {
				active := i == on
				bg, hover, pressed := style.Transparent, pal.rowHover, pal.rowPressed
				if active {
					bg, hover, pressed = pal.rowSelected, pal.rowSelected, pal.rowSelectedPressed
				}
				seg := parts.Segment().Style(
					style.Height(26), style.Padding(0, 12), style.Radius(7),
					style.Background(bg),
					style.Hover(style.Background(hover)),
					style.Pressed(style.Background(pressed)),
					ui.Animate(&ui.Transition{Animation: colorMotion, Colors: true}),
				).Label(text)
				if active {
					chosen(seg, pal)
				}
				seg = pressScale(seg, false, 0.97)
				color, weight := pal.textMuted, 500
				if active {
					color, weight = pal.text, 600
				}
				seg.Children(func() {
					ui.Text(text).Style(style.FontSize(12), style.FontWeight(style.Weight(weight)), style.TextColor(color), style.SingleLine(true))
				})
			}
		})
	})
}

// viewSwitch 是概览与记录之间的切换。
func viewSwitch(pal *palette, sel *ui.Signal[int]) {
	segmented(pal, sel, "视图", []string{"概览", "记录"})
}

// rankFilter 是记录页的等级筛选。原神/星穹铁道用当前频段的星级，
// 绝区零用 S/A/B。
func rankFilter(pal *palette, sel *ui.Signal[int], g *game, ch *channelStats) {
	labels := []string{"仅 S", "S+A", "全部"}
	if g.stars {
		rank := g.spec.rankFor(ch.Type)
		labels = []string{"仅 " + rank.s + " 星", rank.s + "+" + rank.a + " 星", "全部"}
	}
	segmented(pal, sel, "筛选", labels)
}

// messageAction 是消息页中央的操作按钮。
type messageAction struct {
	key       string
	label     string
	busyLabel string
	busy      bool
	primary   bool
	onClick   func()
}

func (a *app) messageBody(pal *palette, g *game, title, detail string, actions []messageAction) {
	ui.Column().Style(style.Grow(1), style.MinHeight(0), style.Align(style.Center), style.Justify(style.Center), style.Padding(24)).Children(func() {
		gameImage(g, 56, pal).Style(style.Margin(0, 0, 18, 0), style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 8, Spread: 0, Color: style.RGBA(0, 0, 0, 0.12)}))
		ui.Text(title).Style(style.FontSize(20), style.FontWeight(650), style.TextColor(pal.text), style.LetterSpacing(-0.2))
		ui.Text(detail).Style(style.FontSize(13), style.TextColor(pal.textMuted), style.MaxWidth(420), style.TextAlign(style.Center), style.LineHeight(1.45), style.Margin(8, 0, 0, 0))
		if len(actions) > 0 {
			ui.Row().Style(style.Gap(10), style.Margin(18, 0, 0, 0)).Children(func() {
				for _, action := range actions {
					a.messageButton(pal, action)
				}
			})
		}
	})
}

func (a *app) messageButton(pal *palette, action messageAction) {
	text := action.label
	if action.busy {
		text = action.busyLabel
	}
	bg, fg := pal.chip, pal.textMuted
	hover, pressed := pal.rowHover, pal.rowPressed
	if action.busy {
		fg = pal.textFaint
	}
	if action.primary {
		bg, fg = pal.accent, style.Hex("#ffffff")
		hover = bg.Mix(style.Hex("#ffffff"), 0.10)
		pressed = bg.Mix(style.Hex("#000000"), 0.12)
		if action.busy {
			fg = style.RGBA(255, 255, 255, 0.75)
		}
	}
	b := ui.ButtonBase().Key(action.key).Style(
		style.Height(30), style.NoShrink(true), style.Padding(0, 16), style.Radius(7),
		style.Align(style.Center), style.Justify(style.Center),
		style.Background(bg),
		style.Hover(style.Background(hover)),
		style.Pressed(style.Background(pressed)),
		ui.Animate(&ui.Transition{Animation: colorMotion, Colors: true}),
	).Label(text).Disabled(action.busy)
	b = pressScale(b, action.busy, 0.97)
	if action.primary {
		raised(b, pal)
	}
	b.Children(func() {
		ui.Text(text).Style(style.FontSize(13), style.FontWeight(500), style.TextColor(fg), style.SingleLine(true))
	})
	b.OnClick(func() {
		if action.onClick != nil {
			action.onClick()
		}
	})
}

// gachaOverview 是仪表盘：概览、保底和最近出金。
func (a *app) gachaOverview(pal *palette, g *game, d *gachaData) {
	ui.ScrollView().Style(style.Grow(1), style.MinHeight(0), style.Padding(14, 28, 24, 28), style.Gap(24)).Children(func() {
		ui.Column().Style(style.Gap(10)).Children(func() {
			meta := "最后记录 " + formatDate(d.LastTime)
			if d.UID != "" {
				meta = "UID " + d.UID + " · " + meta
			}
			sectionHeading(pal, "抽卡概览", meta)
			statCards(pal, g, d)
		})
		if d.HasLostChannels() {
			ui.Column().Style(style.Gap(8)).Children(func() {
				sectionHeading(pal, "各卡池歪卡率", "小保底 · 大保底不计入分母")
				list := ui.Column().Style(style.Background(pal.chip), style.Radius(12), style.Padding(4, 14)).
					Dividers(style.Rule{Width: 1, Color: pal.divider})
				list.Children(func() {
					for _, ch := range d.Channels {
						if ch.LostTracked {
							lostRateRow(pal, g, ch)
						}
					}
				})
			})
		}
		ui.Column().Style(style.Gap(8)).Children(func() {
			// 各频段的最高等级不同（千星奇域常驻颂愿没有 5 星），这里不写具体星级。
			sectionHeading(pal, g.pityTerm, "自上次出金起")
			list := ui.Column().Style(style.Background(pal.chip), style.Radius(12), style.Padding(4, 14)).
				Dividers(style.Rule{Width: 1, Color: pal.divider})
			list.Children(func() {
				for _, ch := range d.Channels {
					channelRow(pal, g, ch)
				}
			})
		})
		ui.Column().Style(style.Gap(8)).Children(func() {
			note := fmt.Sprintf("最近 %d 个 · 共 %d 个", min(len(d.SRecords), recentSCount), d.TotalS)
			sectionHeading(pal, "最近出金", note)
			list := ui.Column().Style(style.Background(pal.chip), style.Radius(12), style.Padding(4, 14), style.Gap(2)).
				Dividers(style.Rule{Width: 1, Color: pal.divider})
			list.Children(func() {
				for i, s := range d.SRecords {
					if i >= recentSCount {
						break
					}
					sPullRow(pal, g, s)
				}
			})
		})
	})
}

// gachaRecords 展示选中频段的完整抽卡记录。
func (a *app) gachaRecords(pal *palette, g *game, d *gachaData, view *gachaView) {
	if len(d.Channels) == 0 {
		return
	}
	ui.Dynamic(func() {
		chanType := view.chanType.Get()
		filter := view.filter.Get()
		ch := recordChannel(d, chanType)
		recs := filterPullRanks(ch.Records, filter)
		ui.Column().Style(style.Grow(1), style.MinHeight(0), style.Padding(14, 28, 20, 28), style.Gap(12)).Children(func() {
			sectionHeading(pal, "卡池记录", fmt.Sprintf("共 %s 条 · 最新在前", formatInt(len(recs))))
			ui.Row().Style(style.Align(style.Start), style.Gap(12)).Children(func() {
				a.channelChips(pal, g, d, ch, view).Style(style.Grow(1))
				rankFilter(pal, view.filter, g, ch)
			})
			panel := ui.Column().Style(style.Grow(1), style.MinHeight(0), style.Background(pal.chip), style.Radius(12), style.Padding(4, 14), style.Overflow(style.Clip))
			panel.Children(func() {
				if len(recs) == 0 {
					msg := "没有记录"
					if len(ch.Records) > 0 {
						msg = "没有符合筛选的记录"
					}
					ui.Column().Style(style.Grow(1), style.MinHeight(0), style.Align(style.Center), style.Justify(style.Center), style.Gap(4)).Children(func() {
						ui.Text(msg).Style(style.FontSize(13), style.TextColor(pal.textFaint))
						if len(ch.Records) > 0 {
							ui.Text("换一个等级筛选试试").Style(style.FontSize(11.5), style.TextColor(pal.textFaint))
						}
					})
					return
				}
				key := fmt.Sprintf("gacha-records-%s-%s-%d", g.id, ch.Type, filter)
				type indexedRecord struct {
					index int
					rec   pullRecord
				}
				items := make([]indexedRecord, len(recs))
				for i, rec := range recs {
					items[i] = indexedRecord{i, rec}
				}
				ui.List(items, func(it indexedRecord) int { return it.index }, func(it indexedRecord, row ui.ListRow) {
					recordRow(pal, g, it.rec, it.index == len(recs)-1)
				}).Key(key).
					Style(style.Grow(1), style.MinHeight(0)).Label("抽卡记录")
			})
		})
	})
}

// recordChannel 返回记录页选中的频段，默认第一个。
func recordChannel(d *gachaData, typ string) *channelStats {
	for i := range d.Channels {
		if d.Channels[i].Type == typ {
			return &d.Channels[i]
		}
	}
	return &d.Channels[0]
}

func (a *app) channelChips(pal *palette, g *game, d *gachaData, selected *channelStats, view *gachaView) ui.Element {
	return ui.Row().Style(style.Wrap(true), style.Gap(6)).Children(func() {
		for i := range d.Channels {
			ch := &d.Channels[i]
			color := g.channelColor(ch.Type, pal)
			on := ch.Type == selected.Type
			bg := pal.chip
			fg := pal.textMuted
			border := style.Transparent
			weight := 500
			if on {
				bg = color.Alpha(0.18)
				fg = pal.text
				weight = 600
				// 常驻频段的颜色接近灰色，仅靠浅色底不够明显。
				border = color.Alpha(0.4)
			}
			b := ui.ButtonBase().Key("gacha-chan-"+g.id+"-"+ch.Type).Style(
				style.Height(28), style.Padding(0, 11), style.Gap(6), style.Radius(8),
				style.Align(style.Center), style.BorderWidth(1), style.BorderColor(border),
				style.Background(bg),
				style.Hover(style.Background(pal.rowHover)),
				style.Pressed(style.Background(pal.rowPressed)),
				ui.Animate(&ui.Transition{Animation: colorMotion, Colors: true}),
			).Label(ch.Name)
			b = pressScale(b, false, 0.97)
			b.Children(func() {
				ui.Box().Style(style.Width(6), style.Height(6), style.NoShrink(true), style.Radius(3), style.Background(color))
				ui.Text(ch.Name).Style(style.FontSize(12), style.FontWeight(style.Weight(weight)), style.TextColor(fg), style.SingleLine(true))
				ui.Text(formatInt(ch.Pulls)).Style(style.FontSize(11), style.TextColor(pal.textFaint), style.FontFeatures("tnum"), style.SingleLine(true))
			})
			b.OnClick(func() {
				if ch.Type != view.chanType.Peek() {
					view.chanType.Set(ch.Type)
				}
			})
		}
	})
}

func recordRow(pal *palette, g *game, r pullRecord, last bool) {
	fg, bg := rankColors(r.Tier, pal)
	row := ui.Row().Style(style.Height(38), style.NoShrink(true), style.Gap(10), style.Align(style.Center))
	if !last {
		row.Style(style.BorderWidth(style.Pad(0, 0, 1, 0)), style.BorderColor(pal.divider))
	}
	row.Children(func() {
		ui.Box().Style(style.Width(20), style.Height(20), style.NoShrink(true), style.Radius(6), style.Background(bg), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			ui.Text(g.rankBadge(r.RankType, r.Tier)).Style(style.FontSize(10.5), style.FontWeight(700), style.TextColor(fg))
		})
		ui.Text(r.Name).Style(style.FontSize(13.5), style.FontWeight(500), style.TextColor(pal.text), style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))
		if r.Tier == 0 {
			if r.Lost {
				recordTag(lostBadge(r.LostStreak), pal.danger)
			}
			if r.Guaranteed {
				recordTag("大保底", pal.accent)
			}
		}
		ui.Text(r.ItemType).Style(style.FontSize(11.5), style.TextColor(pal.textFaint), style.SingleLine(true), style.NoShrink(true))
		ui.Spacer()
		ui.Textf("第 %d 抽", r.Pity).Style(style.FontSize(11.5), style.TextColor(pal.textMuted), style.FontFeatures("tnum"), style.Width(58), style.TextAlign(style.End))
		ui.Text(formatDateTime(r.Time)).Style(style.FontSize(11.5), style.TextColor(pal.textFaint), style.FontFeatures("tnum"), style.SingleLine(true), style.NoShrink(true))
	})
}

// recordTag 是记录名后的状态标记，如「歪」「大保底」。
func recordTag(text string, color style.Color) {
	ui.Box().Style(style.Height(16), style.NoShrink(true), style.Padding(0, 5), style.Radius(4), style.Background(color.Alpha(0.12)), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
		ui.Text(text).Style(style.FontSize(10), style.FontWeight(650), style.TextColor(color), style.SingleLine(true))
	})
}

// lostBadge 返回歪卡标签：单次歪显示「歪」，连续歪卡显示「二连歪」「三连歪」等。
func lostBadge(streak int) string {
	if streak <= 1 {
		return "歪"
	}
	return chineseNumber(streak) + "连歪"
}

// chineseNumber 把 2–99 写成中文数字；更长的连歪直接用阿拉伯数字，避免标签过长。
func chineseNumber(n int) string {
	digits := [...]string{"零", "一", "二", "三", "四", "五", "六", "七", "八", "九"}
	switch {
	case n < 10:
		return digits[n]
	case n < 100:
		tens, ones := n/10, n%10
		s := ""
		if tens > 1 {
			s = digits[tens]
		}
		s += "十"
		if ones > 0 {
			s += digits[ones]
		}
		return s
	default:
		return fmt.Sprintf("%d", n)
	}
}

func rankColors(tier int, pal *palette) (fg, bg style.Color) {
	switch tier {
	case 0:
		return pal.attention, pal.attention.Alpha(0.14)
	case 1:
		c := style.Hex("#8b7bd8")
		if pal.dark {
			c = style.Hex("#a99bf0")
		}
		return c, c.Alpha(0.14)
	default:
		return pal.textFaint, pal.text.Alpha(0.06)
	}
}

func rankLabel(tier int) string {
	switch tier {
	case 0:
		return "S"
	case 1:
		return "A"
	default:
		return "B"
	}
}

// rankName 返回等级在统计中的称呼，如原神/星穹铁道的「5 星」或绝区零的「S 级」。
func (g *game) rankName(tier int) string {
	if g.stars {
		return g.spec.rankFor("").rankAt(tier) + " 星"
	}
	return rankLabel(tier) + " 级"
}

// rankSymbol 返回频段等级在紧凑文本中的称呼，星级按频段规则换算。
func (g *game) rankSymbol(typ string, tier int) string {
	if g.stars {
		return g.spec.rankFor(typ).rankAt(tier) + " 星"
	}
	return rankLabel(tier)
}

// rankBadge 返回记录行里的等级徽标，只显示星级数字。原神/星穹铁道用
// 记录的原始星级，这样千星奇域常驻颂愿的 4 星也能正确显示。
func (g *game) rankBadge(rankType string, tier int) string {
	if g.stars {
		if rankType != "" {
			return rankType
		}
		return g.spec.rankFor("").rankAt(tier)
	}
	return rankLabel(tier)
}

func sectionHeading(pal *palette, title, note string) {
	ui.Row().Style(style.Align(style.Center)).Children(func() {
		ui.Text(title).Style(style.FontSize(15), style.FontWeight(650), style.TextColor(pal.text), style.SingleLine(true))
		ui.Spacer()
		if note != "" {
			ui.Text(note).Style(style.FontSize(11.5), style.TextColor(pal.textFaint), style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))
		}
	})
}

func statCards(pal *palette, g *game, d *gachaData) {
	c := ui.Current()
	lost, smallPity := d.LostStats()
	lostValue, lostNote, lostColor := "—", "暂无可判定卡池", pal.textFaint
	if smallPity > 0 {
		lostValue = fmt.Sprintf("%.2f%%", d.LostRate()*100)
		lostNote = fmt.Sprintf("%d 歪 / %d 次小保底", lost, smallPity)
		lostColor = pal.text
		if lost > 0 {
			lostColor = pal.danger
		}
	}
	sCount, aCount := d.TotalS, d.TotalA
	sRate, aRate := d.SRate(), d.ARate()
	average := d.Average()
	if g.stars {
		// 原神/星穹铁道按真实星级统计；千星奇域常驻颂愿的 4 星也归入 4 星。
		sCount = d.RankCounts[g.spec.sRank]
		aCount = d.RankCounts[g.spec.aRank]
		if d.TotalPulls > 0 {
			sRate = float64(sCount) / float64(d.TotalPulls)
			aRate = float64(aCount) / float64(d.TotalPulls)
		}
		average = 0
		if sCount > 0 {
			average = float64(d.TotalPulls) / float64(sCount)
		}
	}
	cards := []struct {
		label string
		value string
		note  string
		color style.Color
	}{
		{"总抽数", formatInt(d.TotalPulls), g.allTerm, pal.text},
		{g.rankName(0), formatInt(sCount), fmt.Sprintf("出货率 %.2f%%", sRate*100), pal.attention},
		{g.rankName(1), formatInt(aCount), fmt.Sprintf("出货率 %.2f%%", aRate*100), pal.text},
		{"平均出金", averageText(average), "抽 / " + g.rankName(0), pal.text},
		{"歪卡率", lostValue, lostNote, lostColor},
	}
	columns := func() style.TrackList {
		width := c.Size().Get().Width
		cols := 2
		switch {
		case width >= 980:
			cols = len(cards)
		case width >= 600:
			cols = 3
		}
		return style.Repeat(cols, style.Fr(1))
	}
	ui.Box().Style(style.Columns(columns), style.Gap(10)).Children(func() {
		for _, card := range cards {
			statCard(pal, g, card.label, card.value, card.note, card.color)
		}
	})
}

func statCard(pal *palette, g *game, label, value, note string, color style.Color) {
	ui.Column().Key("stat-"+g.id+"-"+label).Style(style.MinWidth(0), style.Background(pal.chip), style.Radius(12), style.Padding(14, 16), style.Gap(3)).Children(func() {
		ui.Text(label).Style(style.FontSize(11.5), style.FontWeight(600), style.TextColor(pal.textMuted), style.SingleLine(true))
		ui.Text(value).Style(style.FontSize(24), style.FontWeight(650), style.TextColor(color), style.FontFeatures("tnum"), style.LetterSpacing(-0.4), style.SingleLine(true)).
			ContentTransition(ui.ContentTransition{Numeric: true})
		ui.Text(note).Style(style.FontSize(11.5), style.TextColor(pal.textFaint), style.SingleLine(true), style.Ellipsis("…"))
	})
}

func channelRow(pal *palette, g *game, ch channelStats) {
	color := g.channelColor(ch.Type, pal)
	ui.Row().Style(style.Height(58), style.NoShrink(true), style.Gap(12), style.Align(style.Center)).Children(func() {
		ui.Box().Style(style.Width(8), style.Height(8), style.NoShrink(true), style.Radius(4), style.Background(color))
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Text(ch.Name).Style(style.FontSize(13.5), style.FontWeight(600), style.TextColor(pal.text), style.SingleLine(true))
			ui.Textf("%s 抽 · %s %d · 平均 %s", formatInt(ch.Pulls), g.rankSymbol(ch.Type, 0), ch.S, averageText(ch.Average)).
				Style(style.FontSize(11.5), style.TextColor(pal.textFaint), style.FontFeatures("tnum"), style.SingleLine(true), style.Ellipsis("…"))
		})
		ui.Column().Style(style.Width(150), style.NoShrink(true), style.Align(style.End), style.Gap(5)).Children(func() {
			ui.Textf("保底 %d / %d", ch.Pity, ch.HardPity).
				Style(style.FontSize(11.5), style.TextColor(pal.textMuted), style.FontFeatures("tnum"), style.SingleLine(true)).
				ContentTransition(ui.ContentTransition{Numeric: true})
			target := float32(0)
			if ch.HardPity > 0 {
				target = min(float32(ch.Pity)/float32(ch.HardPity), 1)
			}
			bar := ui.Box().Key("pity-"+g.id+"-"+ch.Type).Style(style.Width(150), style.Height(5), style.Radius(2.5), style.Background(pal.text.Alpha(0.08)))
			bar.Draw(func(p *ui.Painter, r ui.Rect) {
				if target <= 0 {
					return
				}
				p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * target, H: r.H}, color, r.H/2)
			})
		})
	})
}

func lostRateRow(pal *palette, g *game, ch channelStats) {
	color := g.channelColor(ch.Type, pal)
	value, detail, fg := "—", "暂无小保底记录", pal.textFaint
	rate := ch.LostRate()
	if ch.SmallPityS > 0 {
		value = fmt.Sprintf("%.2f%%", rate*100)
		detail = fmt.Sprintf("%d 歪 / %d 次小保底", ch.LostS, ch.SmallPityS)
		fg = pal.text
		if ch.LostS > 0 {
			fg = pal.danger
		}
	}
	ui.Row().Style(style.Height(52), style.NoShrink(true), style.Gap(12), style.Align(style.Center)).Children(func() {
		ui.Box().Style(style.Width(8), style.Height(8), style.NoShrink(true), style.Radius(4), style.Background(color))
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Text(ch.Name).Style(style.FontSize(13.5), style.FontWeight(600), style.TextColor(pal.text), style.SingleLine(true))
			ui.Text(detail).Style(style.FontSize(11.5), style.TextColor(pal.textFaint), style.FontFeatures("tnum"), style.SingleLine(true), style.Ellipsis("…"))
		})
		ui.Column().Style(style.Width(150), style.NoShrink(true), style.Align(style.End), style.Gap(6)).Children(func() {
			ui.Text(value).Style(style.FontSize(13), style.FontWeight(650), style.TextColor(fg), style.FontFeatures("tnum"), style.SingleLine(true)).
				ContentTransition(ui.ContentTransition{Numeric: true})
			bar := ui.Box().Key("lost-"+g.id+"-"+ch.Type).Style(style.Width(150), style.Height(5), style.Radius(2.5), style.Background(pal.text.Alpha(0.08)))
			target := min(float32(rate), 1)
			bar.Draw(func(p *ui.Painter, r ui.Rect) {
				if target <= 0 {
					return
				}
				p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * target, H: r.H}, pal.danger, r.H/2)
			})
		})
	})
}

func sPullRow(pal *palette, g *game, s sPull) {
	meta := s.ItemType
	if s.Channel != "" {
		if meta != "" {
			meta += " · "
		}
		meta += s.Channel
	}
	ui.Row().Style(style.Height(38), style.NoShrink(true), style.Gap(10), style.Align(style.Center)).Children(func() {
		ui.Box().Style(style.Width(20), style.Height(20), style.NoShrink(true), style.Radius(6), style.Background(pal.attention.Alpha(0.14)), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			ui.Text(g.rankBadge(s.Rank, 0)).Style(style.FontSize(10.5), style.FontWeight(700), style.TextColor(pal.attention))
		})
		ui.Text(s.Name).Style(style.FontSize(13.5), style.FontWeight(500), style.TextColor(pal.text), style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))
		ui.Text(meta).Style(style.FontSize(11.5), style.TextColor(pal.textFaint), style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))
		ui.Spacer()
		ui.Textf("第 %d 抽 · %s", s.Pity, formatDate(s.Time)).
			Style(style.FontSize(11.5), style.TextColor(pal.textFaint), style.FontFeatures("tnum"), style.SingleLine(true), style.NoShrink(true))
	})
}

func averageText(avg float64) string {
	if avg == 0 {
		return "—"
	}
	return fmt.Sprintf("%.1f", avg)
}

func formatDate(s string) string {
	if len(s) >= 10 {
		return s[:10]
	}
	return s
}

func formatDateTime(s string) string {
	if len(s) >= 16 {
		return s[:16]
	}
	return s
}

// formatInt 给数字加上千位分隔符。
func formatInt(n int) string {
	s := fmt.Sprint(n)
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	pre := len(s) % 3
	if pre > 0 {
		b.WriteString(s[:pre])
	}
	for i := pre; i < len(s); i += 3 {
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}

// iconButton 是工具栏里的安静方形图标按钮。
func iconButton(key string, svg *ui.SVG, label string, pal *palette, fn func()) {
	b := ui.ButtonBase().Key(key).Style(
		style.Width(28), style.Height(26), style.Radius(6),
		style.Align(style.Center), style.Justify(style.Center),
		style.Background(style.Transparent), style.TextColor(pal.textMuted),
		style.Hover(style.Background(pal.rowHover), style.TextColor(pal.text)),
		style.Pressed(style.Background(pal.rowPressed), style.TextColor(pal.text)),
		ui.Animate(&ui.Transition{Animation: colorMotion, Colors: true}),
	).Label(label).Tooltip(label)
	b = pressScale(b, false, 0.92)
	b.Children(func() { ui.Icon(svg).Style(style.Width(16), style.Height(16)) })
	b.OnClick(func() {
		fn()
	})
}

// windowControls 画出主窗口的最小化、最大化/还原和关闭按钮。
func (a *app) windowControls(pal *palette) {
	a.windowControlsFor(pal, a.win)
}

// windowControlsFor 画出指定窗口的按钮，供主窗口和设置窗口共用。
func (a *app) windowControlsFor(pal *palette, win *mygo.Window) {
	if !ownControls || win == nil {
		return
	}
	ui.Row().Style(style.Gap(2), style.Align(style.Center), style.NoShrink(true)).Children(func() {
		a.controlButton(pal, "minimize", "最小化", minimizeIcon, false, win.Minimize)
		maximized := win.IsMaximized()
		svg, label := maximizeIcon, "最大化"
		if maximized {
			svg, label = restoreIcon, "还原"
		}
		b := ui.ButtonBase().Key("maximize").Style(
			style.Width(28), style.Height(26), style.Radius(6),
			style.Align(style.Center), style.Justify(style.Center),
			style.TextColor(pal.textMuted),
		).Label(label).Tooltip(label).MaximizeButton()
		styleControl(b, pal, false)
		b = pressScale(b, false, 0.92)
		b.Children(func() { ui.Icon(svg).Style(style.Width(16), style.Height(16)) })
		b.OnClick(func() {
			if maximized {
				win.Unmaximize()
			} else {
				win.Maximize()
			}
			a.bump()
		})
		a.controlButton(pal, "close-window", "关闭", closeIcon, true, win.Close)
	})
}

func (a *app) controlButton(pal *palette, key, label string, svg *ui.SVG, danger bool, fn func()) {
	b := ui.ButtonBase().Key(key).Style(
		style.Width(28), style.Height(26), style.Radius(6),
		style.Align(style.Center), style.Justify(style.Center),
		style.TextColor(pal.textMuted),
	).Label(label).Tooltip(label)
	styleControl(b, pal, danger)
	b = pressScale(b, false, 0.92)
	b.Children(func() { ui.Icon(svg).Style(style.Width(16), style.Height(16)) })
	b.OnClick(func() {
		fn()
	})
}

func styleControl(b ui.Element, pal *palette, danger bool) {
	if danger {
		b.Style(
			style.Background(style.Transparent),
			style.Hover(style.Background(pal.danger), style.TextColor(style.Hex("#ffffff"))),
			style.Pressed(style.Background(pal.danger), style.TextColor(style.Hex("#ffffff"))),
			ui.Animate(&ui.Transition{Animation: colorMotion, Colors: true}),
		)
		return
	}
	b.Style(
		style.Background(style.Transparent),
		style.Hover(style.Background(pal.rowHover), style.TextColor(pal.text)),
		style.Pressed(style.Background(pal.rowPressed), style.TextColor(pal.text)),
		ui.Animate(&ui.Transition{Animation: colorMotion, Colors: true}),
	)
}

// appWindowOptions 统一主窗口和设置窗口的标题栏风格。
func appWindowOptions(opts mygo.WindowOptions) mygo.WindowOptions {
	if ownControls {
		// 隐藏系统标题栏和按钮，由界面自己绘制，保留阴影、圆角和缩放边。
		opts.TitleBarStyle = mygo.TitleBarHidden
		opts.HideWindowButtons = true
		opts.AutoHideMenuBar = true
	} else {
		// macOS 保留交通灯，把它嵌进界面。
		opts.TitleBarStyle = mygo.TitleBarHiddenInset
		opts.TitleBarHeight = 60
	}
	return opts
}

func main() {
	// 原生更新窗口，固定显示简体中文；不为更新功能额外依赖 WebView。
	mygo.Use(updater.New(updater.Options{Language: "zh-Hans"}))
	a := newApp()
	mygo.App.WhenReady(func() {
		// 账号切换需要扫描数据目录；读不到时只是不显示账号入口。
		if root, err := mygo.App.Path(mygo.PathUserData); err == nil {
			a.dataRoot = root
		}
		opts := appWindowOptions(mygo.WindowOptions{
			Title:     "Hoyo Gacha",
			Width:     960,
			Height:    680,
			MinWidth:  720,
			MinHeight: 480,
			// 记住上次关闭时的窗口位置。
			StateKey: "main",
			Content:  ui.View(a.view),
		})
		a.win = mygo.NewWindow(opts)
		win := a.win
		// 最大化状态改变时重绘窗口按钮。
		win.OnMaximize(func() { a.bump() })
		win.OnUnmaximize(func() { a.bump() })
		// 数据文件在后台读取，读完再交给界面线程。
		go func() {
			type result struct {
				game *game
				data *gachaData
				err  error
			}
			results := make([]result, 0, len(games))
			for i := range games {
				g := &games[i]
				if g.load == nil {
					continue
				}
				d, err := g.load()
				results = append(results, result{g, d, err})
			}
			win.Update(func() {
				for _, r := range results {
					if r.game.apply != nil {
						r.game.apply(a, r.data, r.err)
					}
				}
				a.bump()
			})
		}()
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
