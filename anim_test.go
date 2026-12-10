package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// 保留模式下 Enter 过渡只在父节点上一帧已存在时播放，因此页面、
// 游戏与设置页的切换都必须发生在稳定的宿主内。这些测试用动画起点
// 和终点的几何差来防止重构把宿主变回一次性构建。

func TestPageSwitchAnimation(t *testing.T) {
	a := newApp()
	a.selected = "zzz"
	a.zzz = testZZZData(t)
	a.zzzLoaded = true
	tt := ui.NewTester(a.view, 960, 680)
	defer noUntracked(t, tt)

	if err := tt.Click("记录"); err != nil {
		t.Fatal(err)
	}
	early, ok := tt.Find("卡池记录")
	if !ok {
		t.Fatalf("点击后没有卡池记录文本，现有 %q", tt.Texts())
	}
	tt.Advance(500 * time.Millisecond)
	late, _ := tt.Find("卡池记录")
	if early.Y <= late.Y {
		t.Errorf("页面切换没有进入动画：early.Y=%v late.Y=%v", early.Y, late.Y)
	}
}

func TestGameSwitchAnimation(t *testing.T) {
	a := newApp()
	a.genshin = testGenshinData(t)
	a.genshinLoaded = true
	a.starrail = testStarRailData(t)
	a.starrailLoaded = true
	tt := ui.NewTester(a.view, 960, 680)
	defer noUntracked(t, tt)

	if err := tt.Click("崩坏：星穹铁道"); err != nil {
		t.Fatal(err)
	}
	early, ok := tt.Find("抽卡概览")
	if !ok {
		t.Fatalf("切换后没有抽卡概览，现有 %q", tt.Texts())
	}
	tt.Advance(500 * time.Millisecond)
	late, _ := tt.Find("抽卡概览")
	if early.Y <= late.Y {
		t.Errorf("游戏切换没有进入动画：early.Y=%v late.Y=%v", early.Y, late.Y)
	}
}

func TestSettingsPageAnimation(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.settingsView, 800, 640)
	defer noUntracked(t, tt)

	if err := tt.Click("关于"); err != nil {
		t.Fatal(err)
	}
	early, ok := tt.Find("致谢")
	if !ok {
		t.Fatalf("切换后没有致谢，现有 %q", tt.Texts())
	}
	tt.Advance(500 * time.Millisecond)
	late, _ := tt.Find("致谢")
	if early.Y <= late.Y {
		t.Errorf("设置页切换没有进入动画：early.Y=%v late.Y=%v", early.Y, late.Y)
	}
}

func TestLoadToReadyAnimation(t *testing.T) {
	a := newApp()
	a.selected = "zzz"
	tt := ui.NewTester(a.view, 960, 680)
	defer noUntracked(t, tt)
	if !tt.HasText("正在读取绝区零抽卡记录…") {
		t.Fatalf("首帧应在加载中，现有 %q", tt.Texts())
	}

	a.zzz = testZZZData(t)
	a.zzzLoaded = true
	a.bump()
	tt.Frame()
	early, ok := tt.Find("抽卡概览")
	if !ok {
		t.Fatalf("就绪后没有抽卡概览，现有 %q", tt.Texts())
	}
	tt.Advance(500 * time.Millisecond)
	late, _ := tt.Find("抽卡概览")
	if early.Y <= late.Y {
		t.Errorf("加载完成没有进入动画：early.Y=%v late.Y=%v", early.Y, late.Y)
	}
}

// toastDarkest 返回矩形 r 附近最暗像素的 R 值：toast 的深色背景在
// 淡入时从透明逐渐变深。
func toastDarkest(tt *ui.Tester, r ui.Rect) uint8 {
	img := tt.Image()
	dark := uint8(255)
	for y := int(r.Y) - 4; y < int(r.Y+r.H)+8; y++ {
		for x := int(r.X) - 20; x < int(r.X+r.W)+20; x++ {
			if c := img.RGBAAt(x, y); c.R < dark {
				dark = c.R
			}
		}
	}
	return dark
}

// toastShown 报告 toast 行（深色背景）是否还画在矩形 r 附近。
func toastShown(tt *ui.Tester, r ui.Rect) bool {
	img := tt.Image()
	for y := int(r.Y) - 4; y < int(r.Y+r.H)+8; y++ {
		for x := int(r.X) - 20; x < int(r.X+r.W)+20; x++ {
			c := img.RGBAAt(x, y)
			if c.R < 100 && c.G < 100 && c.B < 100 {
				return true
			}
		}
	}
	return false
}

// TestToastAnimation 确认结果消息在出现和消失时都是淡入淡出。v1 的
// 主题默认 toast 外观没有动画，迁移后消息会瞬间出现、瞬间消失。
func TestToastAnimation(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.view, 960, 680)
	defer noUntracked(t, tt)

	// 用一秒的存活时间，让退出时机在测试里可控。
	a.context.AddToast(ui.Toast{Title: "已导入 5 条记录", Timeout: time.Second})
	tt.Frame()
	earlyRect, ok := tt.Find("已导入 5 条记录")
	if !ok {
		t.Fatalf("弹出后没有 toast，现有 %q", tt.Texts())
	}
	early := toastDarkest(tt, earlyRect)
	tt.Advance(500 * time.Millisecond)
	late, _ := tt.Find("已导入 5 条记录")
	if lateDark := toastDarkest(tt, late); early <= lateDark {
		t.Errorf("toast 没有淡入：早期最暗 %d，稳定后 %d", early, lateDark)
	}
	if earlyRect.Y != late.Y {
		t.Errorf("toast 应原地淡入，而不是滑入：early.Y=%v late.Y=%v", earlyRect.Y, late.Y)
	}
	if !toastShown(tt, late) {
		t.Fatalf("toast 没有画出来：%+v", late)
	}

	// 关闭时用 Exit 淡出：退出中的 toast 背景还在，动画结束后消失。
	a.context.CloseToast("")
	tt.Frame()
	if !toastShown(tt, late) {
		t.Errorf("退出动画期间 toast 不应立刻消失：%+v", late)
	}
	tt.Advance(600 * time.Millisecond)
	if toastShown(tt, late) {
		t.Errorf("退出动画结束后 toast 应已消失：%+v", late)
	}
}

// TestVersionBumpKeepsAnimations 确认普通的状态更新（刷新进度等
// version 变化）不会重播页面切换动画：Dynamic 重建时只有逻辑键
// 变化才带 Enter。
func TestVersionBumpKeepsAnimations(t *testing.T) {
	a := newApp()
	a.selected = "zzz"
	a.zzz = testZZZData(t)
	a.zzzLoaded = true
	tt := ui.NewTester(a.view, 960, 680)
	defer noUntracked(t, tt)

	a.bump()
	tt.Frame()
	early, ok := tt.Find("抽卡概览")
	if !ok {
		t.Fatalf("版本更新后没有抽卡概览，现有 %q", tt.Texts())
	}
	tt.Advance(500 * time.Millisecond)
	late, _ := tt.Find("抽卡概览")
	if early.Y != late.Y {
		t.Errorf("版本更新重播了页面动画：early.Y=%v late.Y=%v", early.Y, late.Y)
	}
}

func TestRefreshOverlayAnimation(t *testing.T) {
	a := newApp()
	a.selected = "zzz"
	a.zzz = testZZZData(t)
	a.zzzLoaded = true
	tt := ui.NewTester(a.view, 960, 680)
	defer noUntracked(t, tt)

	a.zzzFetching = true
	a.zzzStatus = "正在读取调频记录…"
	a.syncRefreshOpen()
	a.bump()
	tt.Frame()
	early, ok := tt.Find("正在读取调频记录…")
	if !ok {
		t.Fatalf("刷新开始后没有遮罩，现有 %q", tt.Texts())
	}
	tt.Advance(500 * time.Millisecond)
	late, _ := tt.Find("正在读取调频记录…")
	if early.Y <= late.Y {
		t.Errorf("刷新遮罩没有进入动画：early.Y=%v late.Y=%v", early.Y, late.Y)
	}

	// 刷新结束：Exit 让遮罩淡出，而不是立刻消失。角落像素在淡出中
	// 仍被遮罩压暗，动画结束后回到背景。
	a.zzzFetching = false
	a.syncRefreshOpen()
	a.bump()
	tt.Frame()
	fading := tt.Image().RGBAAt(2, 2)
	tt.Advance(600 * time.Millisecond)
	settled := tt.Image().RGBAAt(2, 2)
	if fading == settled {
		t.Errorf("退出动画期间遮罩不应立刻消失：角落 %v", fading)
	}
}
