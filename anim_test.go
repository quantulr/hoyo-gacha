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
