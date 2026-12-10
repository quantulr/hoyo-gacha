package main

import (
	"math/big"
	"path/filepath"
	"sort"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// gachaAccounts 返回一款游戏数据目录里已有导出文件的 UID，按数字升序。
func gachaAccounts(root, game string) []string {
	matches, err := filepath.Glob(filepath.Join(gameDataDir(root, game), "gacha-list-*.json"))
	if err != nil {
		return nil
	}
	uids := make([]string, 0, len(matches))
	for _, path := range matches {
		if uid := gachaUIDFromPath(path); uid != "" {
			uids = append(uids, uid)
		}
	}
	sort.Slice(uids, func(i, j int) bool {
		a, okA := new(big.Int).SetString(uids[i], 10)
		b, okB := new(big.Int).SetString(uids[j], 10)
		if okA && okB {
			return a.Cmp(b) < 0
		}
		return uids[i] < uids[j]
	})
	return uids
}

// switchGachaAccount 读入指定账号并交给界面；读入成功会更新统一配置的 current。
func switchGachaAccount(root string, a *app, g *game, uid string) error {
	d, err := loadGachaAccount(root, g.id, uid)
	if err != nil {
		return err
	}
	if g.apply != nil {
		g.apply(a, d, nil)
	}
	return nil
}

// switchAccount 切换当前游戏的账号，失败时保留原来的记录并提示原因。
func (a *app) switchAccount(g *game, uid string) {
	if err := switchGachaAccount(a.dataRoot, a, g, uid); err != nil {
		a.showToast("切换账号失败：" + err.Error())
	}
	a.bump()
}

// accountMenuOpen 返回账号菜单的展开状态；菜单需要跨帧保持同一个信号。
func (a *app) accountMenuOpen(game string) *ui.Signal[bool] {
	if a.accountOpen == nil {
		a.accountOpen = map[string]*ui.Signal[bool]{}
	}
	open := a.accountOpen[game]
	if open == nil {
		open = ui.NewSignal(false)
		a.accountOpen[game] = open
	}
	return open
}

// accountMenu 在标题栏显示当前账号，展开后列出该游戏已有的账号。
func (a *app) accountMenu(pal *palette, g *game, d *gachaData) {
	if a.dataRoot == "" || d == nil || d.UID == "" {
		return
	}
	open := a.accountMenuOpen(g.id)
	m := ui.MenuBase(open)
	bg, fg := pal.chip, pal.textMuted
	if open.Peek() {
		bg, fg = pal.rowSelected, pal.text
	}
	trigger := m.Trigger.Key("account-"+g.id).Style(
		s.Height(24), s.Shrink(0), s.Padding(0, 8), s.Gap(4),
		s.Radius(6), s.Align(s.Center),
		s.Background(bg),
		s.Hover(s.Background(pal.rowHover), s.TextColor(pal.text)),
		s.Pressed(s.Background(pal.rowPressed), s.TextColor(pal.text)),
		ui.Animate(&ui.Transition{Animation: colorMotion, Colors: true}),
	).Label("切换账号").Tooltip("切换账号")
	trigger = pressScale(trigger, false, 0.97)
	trigger.Children(func() {
		ui.Text("UID "+d.UID).Style(s.FontSize(12), s.FontWeight(500), s.TextColor(fg), s.SingleLine(true))
		alignIconText(ui.Icon(chevronDownIcon).Style(s.Width(10), s.Height(10), s.TextColor(fg), s.NoShrink(true)))
	})
	m.Popup(func(panel ui.Element) {
		panel.Style(
			s.MinWidth(148), s.Padding(4), s.Radius(9), s.Background(pal.card),
			s.BorderWidth(1), s.BorderColor(pal.text.Alpha(0.12)),
			s.Shadow(s.BoxShadow{X: 0, Y: 8, Blur: 24, Spread: 0, Color: s.RGBA(0, 0, 0, 0.18)}),
		)
		// 菜单每次打开时读取一次账号列表；切换后视图会重建。
		selected := ui.NewSignal(d.UID)
		for _, uid := range gachaAccounts(a.dataRoot, g.id) {
			item := m.RadioItem(selected, uid).Style(
				s.Padding(7, 10), s.Radius(6),
				s.Hover(s.Background(pal.rowHover)),
				s.Focused(s.Background(pal.rowHover)),
			).Label("UID " + uid)
			item.OnClick(func() {
				if uid != d.UID {
					a.switchAccount(g, uid)
				}
			})
			item.Children(func() {
				ui.Text("UID "+uid).Style(s.FontSize(12.5), s.TextColor(pal.text), s.SingleLine(true), s.Grow(1))
				if uid == d.UID {
					alignIconText(ui.Icon(checkIcon).Style(s.Width(12), s.Height(12), s.TextColor(pal.accent), s.NoShrink(true)))
				}
			})
		}
	})
}
