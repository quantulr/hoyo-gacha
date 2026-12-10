package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// game 是一款由本应用管理抽卡记录的游戏。各游戏的实现在同名文件里。
type game struct {
	id           string
	name         string
	tagline      string
	art          *ui.Bitmap
	allTerm      string    // 总抽数的说明，如“全部跃迁”
	pityTerm     string    // 保底标题，如“跃迁保底”
	stars        bool      // 等级用星级展示（原神、星穹铁道）；否则用 S/A/B
	spec         gachaSpec // 等级与保底规则
	channels     []string  // 导入时用于确认文件属于该游戏
	body         func(a *app, pal *palette, g *game)
	channelColor func(typ string, pal *palette) s.Color
	refresh      func(a *app)                          // 不支持自动获取时为空
	fetching     func(a *app) (status string, ok bool) // 刷新状态
	load         func() (*gachaData, error)
	apply        func(a *app, d *gachaData, err error)
	data         func(a *app) *gachaData // 已读入的数据，未读完时为 nil
	noRecords    func(a *app) bool       // 读入完成但没有记录，页面中央已有导入按钮
	annotate     func(d *gachaData)      // 读入后的补充处理，如标记歪
}

// games 是侧边栏里的全部游戏，顺序即显示顺序。在 init 里赋值，避免各游戏
// 的读盘函数经由 gameByID 形成初始化循环。
var games []game

func init() {
	games = []game{genshinGame, starRailGame, zzzGame}
}

// gameByID 返回 id 对应的游戏；没有时返回 nil。
func gameByID(id string) *game {
	for i := range games {
		if games[i].id == id {
			return &games[i]
		}
	}
	return nil
}
