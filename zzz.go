package main

import s "github.com/egoist/mygo/style"

// zzzGame 是绝区零在应用里的入口。
var zzzGame = game{
	id:           "zzz",
	name:         "绝区零",
	tagline:      "新艾利都的委托档案",
	art:          gameArt("zzz.png"),
	allTerm:      "全部频段",
	pityTerm:     "频段保底",
	spec:         zzzSpec,
	channels:     zzzChannelOrder,
	body:         (*app).zzzBody,
	channelColor: zzzChannelColor,
	refresh:      (*app).refreshZZZ,
	fetching:     (*app).zzzFetchState,
	load:         loadZZZData,
	apply:        (*app).applyZZZData,
	data:         (*app).zzzData,
	noRecords:    (*app).zzzNoRecords,
	annotate:     annotateZZZLoaded,
}

// zzzSpec 是绝区零的等级与保底规则。
var zzzSpec = gachaSpec{
	sRank: "4",
	aRank: "3",
	bRank: "2",
	pity:  map[string]int{"3": 80, "103": 80, "5": 80},
}

// loadZZZData 从应用数据目录读取绝区零的抽卡数据。
func loadZZZData() (*gachaData, error) {
	return loadGameData("zzz")
}

// loadZZZGame 从 root 读取统一配置指向的绝区零抽卡文件。
func loadZZZGame(root string) (*gachaData, error) {
	return loadGachaGame(root, "zzz")
}

// parseZZZ 解析绝区零抽卡导出文件。
func parseZZZ(data []byte) (*gachaData, error) {
	return parseGacha(data, "zzz")
}

// newZZZData 按绝区零频段汇总记录。
func newZZZData(exp *gachaExport) *gachaData {
	return newGachaData(exp, "zzz")
}

func (a *app) applyZZZData(d *gachaData, err error) {
	a.zzz, a.zzzErr, a.zzzLoaded = d, err, true
}

func (a *app) zzzData() *gachaData { return a.zzz }

// zzzNoRecords 表示已读取但没有记录，页面中央会提供导入按钮。
func (a *app) zzzNoRecords() bool {
	return a.zzzLoaded && a.zzzErr == nil && (a.zzz == nil || a.zzz.TotalPulls == 0)
}

// zzzBody 按数据状态展示绝区零的抽卡概览。
func (a *app) zzzBody(pal *palette, g *game) {
	a.gachaBody(pal, g, a.zzz, a.zzzErr, a.zzzLoaded, &a.zzzView,
		"导入 gacha-list-*.json 文件，或先在游戏内打开「调频记录」页，再点「刷新记录」获取。")
}

func (a *app) zzzFetchState() (string, bool) {
	return a.zzzStatus, a.zzzFetching
}

// refreshZZZ 在后台读取日志并抓取记录，完成后回到主线程刷新界面。
func (a *app) refreshZZZ() {
	if a.zzzFetching {
		return
	}
	a.zzzFetching = true
	a.zzzStatus = "正在读取游戏日志…"
	a.syncRefreshOpen()
	a.bump()
	go func() {
		res, err := refreshZZZData(func(msg string) {
			a.publish(func() {
				a.zzzStatus = msg
				a.bump()
			})
		})
		a.publish(func() {
			a.zzzFetching = false
			a.syncRefreshOpen()
			if err != nil {
				a.zzzStatus = ""
				a.showToast("刷新失败：" + err.Error())
				a.bump()
				return
			}
			d, loadErr := loadZZZData()
			a.applyZZZData(d, loadErr)
			if loadErr != nil {
				a.zzzStatus = ""
				a.showToast("刷新成功，但读取数据失败：" + loadErr.Error())
				a.bump()
				return
			}
			a.zzzStatus = ""
			a.showToast(res.Message())
			a.bump()
		})
	}()
}

// annotateZZZLoaded 给刚读入的绝区零记录标记歪。
func annotateZZZLoaded(d *gachaData) {
	if set, err := loadZZZBanners(); err == nil {
		annotateZZZLost(d, set.Banners)
	}
}

// zzzChannelColor 返回绝区零各频段的标识色。
func zzzChannelColor(typ string, pal *palette) s.Color {
	purple, teal := channelHues(pal)
	switch typ {
	case "2", "102":
		return pal.attention
	case "3", "103":
		return purple
	case "5":
		return teal
	default:
		return pal.textMuted
	}
}
