package main

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// settingsNavItem 是设置窗口侧边栏的一项。
type settingsNavItem struct {
	id    string
	title string
	icon  *ui.SVG
}

var settingsNav = []settingsNavItem{
	{"general", "通用", settingsIcon},
	{"about", "关于", aboutIcon},
}

// openSettings 打开独立的设置窗口；已经打开时只把它带到前台。
func (a *app) openSettings() {
	if a.settingsWin != nil {
		a.settingsWin.Show()
		a.settingsWin.Focus()
		return
	}
	if a.settingsPage == "" {
		a.settingsPage = "general"
	}
	a.settingsWin = mygo.NewWindow(appWindowOptions(mygo.WindowOptions{
		Title:     "设置",
		Width:     760,
		Height:    560,
		MinWidth:  640,
		MinHeight: 440,
		StateKey:  "settings",
		Content:   ui.View(a.settingsView),
	}))
	a.settingsWin.OnClosed(func() {
		a.settingsWin = nil
	})
	a.settingsWin.OnMaximize(func() { a.bump() })
	a.settingsWin.OnUnmaximize(func() { a.bump() })
}

func (a *app) settingsView() {
	c := ui.Current()
	pal := paletteFor()
	applyTheme(pal)
	base, glow := backdrop(pal)
	c.Root().Style(ui.GradientFill(base))
	row := ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch), ui.GradientFill(glow))
	row.Children(func() {
		ui.Dynamic(func() {
			a.version.Get()
			a.settingsSidebar(pal)
		})
		a.settingsContent(pal)
	})
}

// settingsSidebar 与主窗口一样是一条透明侧边栏，底部显示版本。
func (a *app) settingsSidebar(pal *palette) {
	top := float32(16)
	if !ownControls {
		// 让开 macOS 的交通灯按钮。
		top = 62
	}
	ui.Column().Style(s.Width(200), s.NoShrink(true), s.Padding(top, 10, 12, 10), s.Gap(2)).
		DragWindow().Children(func() {
		for _, p := range settingsNav {
			a.settingsNavItem(pal, p)
		}
		ui.Spacer()
		ui.Text(versionText()).Style(s.FontSize(11), s.TextColor(pal.textFaint), s.Padding(0, 10, 8, 10))
	})
}

func (a *app) settingsNavItem(pal *palette, p settingsNavItem) {
	selected := a.settingsPage == p.id
	bg, hover, pressed := s.Transparent, pal.rowHover, pal.rowPressed
	if selected {
		bg, hover, pressed = pal.rowSelected, pal.rowSelected, pal.rowSelectedPressed
	}
	item := ui.ButtonBase().Key("settings-"+p.id).Style(
		s.Height(32), s.NoShrink(true), s.Padding(0, 10), s.Gap(10), s.Radius(8),
		s.Justify(s.Start), s.Align(s.Center),
		s.Background(bg),
		s.Hover(s.Background(hover)),
		s.Pressed(s.Background(pressed)),
		ui.Animate(&ui.Transition{Animation: colorMotion, Colors: true}),
	).Label(p.title)
	if pal.dark {
		item.Style(s.BorderWidth(1), s.BorderColor(s.Transparent)) // 给选中项的描边留出位置
	}
	if selected {
		chosen(item, pal)
	}
	item.Children(func() {
		iconColor := pal.textMuted
		if selected {
			iconColor = pal.accent
		}
		ui.Icon(p.icon).Style(s.Width(15), s.Height(15), s.TextColor(iconColor))
		ui.Text(p.title).Style(s.FontSize(13.5), s.TextColor(pal.text), s.SingleLine(true))
	})
	item.OnClick(func() {
		if a.settingsPage != p.id {
			a.settingsPage = p.id
			a.bump()
		}
	})
}

// settingsPageFor 返回当前设置页；无效值时退回第一页。
func settingsPageFor(id string) settingsNavItem {
	for _, p := range settingsNav {
		if p.id == id {
			return p
		}
	}
	return settingsNav[0]
}

// settingsContent 是设置窗口右侧的卡片：固定标题栏，内容在下面滚动。
// 卡片与滚动宿主只建一次，切页时新页面进入的是稳定的父节点，
// Enter 过渡才会播放。
func (a *app) settingsContent(pal *palette) {
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Padding(8)).Children(func() {
		card := ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Radius(14), s.Background(pal.card), s.Overflow(s.Clip))
		paned(card, pal)
		card.Children(func() {
			ui.Dynamic(func() {
				a.version.Get()
				page := settingsPageFor(a.settingsPage)
				ui.Row().Style(s.Height(48), s.NoShrink(true), s.Padding(0, 10, 0, 20), s.Gap(8), s.Align(s.Center)).DragWindow().Children(func() {
					ui.Text(page.title).Style(s.FontSize(15), s.FontWeight(650), s.TextColor(pal.text)).
						ContentTransition(ui.ContentTransition{Animation: colorMotion})
					ui.Spacer()
					a.windowControlsFor(pal, a.settingsWin)
				})
			})
			ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Padding(14, 28, 26, 28)).Children(func() {
				ui.Dynamic(func() {
					a.version.Get()
					page := settingsPageFor(a.settingsPage)
					bodyKey := "settings-page-" + page.id
					pageEnter := bodyKey != a.lastSettingsPage
					a.lastSettingsPage = bodyKey
					body := ui.Column().Key(bodyKey).Style(
						s.Gap(22), s.MaxWidth(620),
						swapEnter(pageEnter),
						ui.Animate(&ui.Transition{Animation: pageSpring, Pose: true, Opacity: true}),
					)
					body.Children(func() {
						switch page.id {
						case "general":
							a.generalSettings(pal)
						case "about":
							a.aboutSettings(pal)
						}
					})
				})
			})
		})
	})
}

func (a *app) generalSettings(pal *palette) {
	c := ui.Current()
	settingsGroup(pal, "更新", "", func() {
		settingRow(pal, "当前版本", "Hoyo Gacha "+versionText()+"。启动后会自动检查更新，下载后下次启动生效。", func() {
			settingsButton(pal, "check-updates", "检查更新", nil, func() {
				updater.CheckForUpdates()
			})
		})
	})
	if dir, err := mygo.App.Path(mygo.PathUserData); err == nil && dir != "" {
		settingsGroup(pal, "数据", "", func() {
			settingRow(pal, "数据目录", dir, func() {
				settingsButton(pal, "open-data-dir", "打开文件夹", nil, func() {
					if err := mygo.Shell.OpenPath(dir); err != nil {
						c.Toast("无法打开数据目录")
					}
				})
			})
		})
	}
}

func (a *app) aboutSettings(pal *palette) {
	border := s.RGBA(0, 0, 0, 0.10)
	if pal.dark {
		border = s.RGBA(255, 255, 255, 0.12)
	}
	ui.Column().Style(s.Align(s.Center), s.Padding(4, 0, 14, 0)).Children(func() {
		ui.Image(appIcon).Style(s.Width(72), s.Height(72), s.Radius(16), s.BorderWidth(0.5), s.BorderColor(border), s.Shadow(s.BoxShadow{X: 0, Y: 6, Blur: 16, Spread: -8, Color: s.RGBA(0, 0, 0, 0.28)}))
		ui.Text("Hoyo Gacha").Style(s.FontSize(21), s.FontWeight(650), s.TextColor(pal.text), s.LetterSpacing(-0.3), s.Margin(14, 0, 2, 0))
		ui.Text("原神 · 崩坏：星穹铁道 · 绝区零 抽卡记录管理器").
			Style(s.FontSize(12.5), s.TextColor(pal.textMuted), s.TextAlign(s.Center))
		ui.Text(versionText()).Style(s.FontSize(11.5), s.TextColor(pal.textFaint), s.Margin(4, 0, 0, 0))
	})
	settingsGroup(pal, "致谢", "感谢这些项目提供的抓取流程与导出参考；历史卡池数据来自 Biligame Wiki。", func() {
		aboutProjectRow(pal, "biuuu/genshin-wish-export", "祈愿记录导出工具",
			"https://github.com/biuuu/genshin-wish-export")
		aboutProjectRow(pal, "Trrrrw/genshin-wish-export", "祈愿记录导出与千星奇域颂愿规则",
			"https://github.com/Trrrrw/genshin-wish-export")
		aboutProjectRow(pal, "biuuu/star-rail-warp-export", "跃迁记录导出与抓取流程",
			"https://github.com/biuuu/star-rail-warp-export")
		aboutProjectRow(pal, "earthjasonlin/zzz-signal-search-export", "绝区零调频记录导出与抓取流程",
			"https://github.com/earthjasonlin/zzz-signal-search-export")
	})
	ui.Text("本项目是非官方工具，与米哈游 / HoYoverse 无关联。").
		Style(s.FontSize(11.5), s.TextColor(pal.textFaint), s.TextAlign(s.Center), s.Padding(0, 8))
}

func aboutProjectRow(pal *palette, name, detail, url string) {
	c := ui.Current()
	settingRow(pal, name, detail, func() {
		settingsButton(pal, "open-"+name, "查看", externalIcon, func() {
			c.OpenURL(url)
		})
	})
}

// settingsRows 统计当前分组已画出的行，用来在行间画分隔线。
var settingsRows int

// settingsGroup 是一组设置项，放在 Kero 风格的浅色面板上。
func settingsGroup(pal *palette, title, note string, fn func()) {
	ui.Column().Style(s.Gap(8)).Children(func() {
		if title != "" {
			ui.Text(title).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(pal.textMuted), s.Padding(0, 4))
		}
		if fn != nil {
			settingsRows = 0
			ui.Column().Style(s.Radius(12), s.Background(pal.chip), s.Padding(4, 16)).Children(fn)
		}
		if note != "" {
			ui.Text(note).Style(s.FontSize(12), s.TextColor(pal.textFaint), s.LineHeight(1.4), s.Padding(0, 4))
		}
	})
}

// settingRow 是分组里的一行：左侧标签与说明，右侧控件。
func settingRow(pal *palette, label, detail string, control func()) {
	if settingsRows++; settingsRows > 1 {
		ui.Box().Style(s.Height(1), s.NoShrink(true), s.Background(pal.divider))
	}
	ui.Row().Style(s.Padding(11, 0), s.Gap(16), s.Align(s.Center)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			ui.Text(label).Style(s.FontSize(13.5), s.TextColor(pal.text))
			if detail != "" {
				ui.Text(detail).Style(s.FontSize(12), s.TextColor(pal.textMuted), s.LineHeight(1.35))
			}
		})
		if control != nil {
			ui.Row().Style(s.NoShrink(true), s.Gap(8), s.Align(s.Center)).Children(control)
		}
	})
}

// settingsButton 是设置卡片上的按钮，外观与 Kero 的次级按钮一致。
func settingsButton(pal *palette, key, label string, iconSVG *ui.SVG, action func()) {
	b := ui.ButtonBase().Key(key).Style(
		s.Height(28), s.NoShrink(true), s.Padding(0, 12), s.Gap(6), s.Radius(7), s.Align(s.Center),
		s.Background(pal.control), s.TextColor(pal.text),
		s.Hover(s.Background(pal.controlHover)),
		s.Pressed(s.Background(pal.control.Mix(s.Hex("#000000"), 0.08))),
		ui.Animate(&ui.Transition{Animation: colorMotion, Colors: true}),
	).Label(label)
	b = pressScale(b, false, 0.97)
	raised(b, pal)
	b.Children(func() {
		ui.Text(label).Style(s.FontSize(12.5), s.FontWeight(500), s.SingleLine(true))
		if iconSVG != nil {
			ui.Icon(iconSVG).Style(s.Width(12), s.Height(12), s.TextColor(pal.text.Alpha(0.75)))
		}
	})
	b.OnClick(func() {
		action()
	})
}

// versionText 是界面里显示的版本号；测试和未打包运行时退回“开发版”。
func versionText() string {
	if v := mygo.App.Version(); v != "" {
		return "v" + v
	}
	return "开发版"
}
