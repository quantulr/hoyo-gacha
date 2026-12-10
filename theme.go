package main

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// palette 是参考 Kero 的配色，按浅色和深色外观区分。
type palette struct {
	dark               bool
	text               style.Color
	textMuted          style.Color
	textFaint          style.Color
	rowHover           style.Color
	rowPressed         style.Color
	rowSelected        style.Color
	rowSelectedPressed style.Color
	card               style.Color
	chip               style.Color
	control            style.Color
	controlHover       style.Color
	divider            style.Color
	accent             style.Color
	attention          style.Color
	danger             style.Color
}

// 全应用共用的动效。颜色用短曲线，位置用可打断的弹簧；系统开启
// “减少动态效果”时，MyGo 会直接落到目标值。
var (
	colorMotion = ui.Animation{Duration: 140 * time.Millisecond, Ease: ui.EaseOut}
	pressSpring = ui.Animation{Spring: ui.SpringOptions{Duration: 180 * time.Millisecond}}
	pageSpring  = ui.Animation{Spring: ui.SpringOptions{Duration: 200 * time.Millisecond}}
	barSpring   = ui.Animation{Spring: ui.SpringOptions{Duration: 320 * time.Millisecond}}
	fadeMotion  = ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut}
)

var lightPalette = palette{
	text:               style.Hex("#1d1d1f"),
	textMuted:          style.Hex("#6e6e78"),
	textFaint:          style.Hex("#a3a3ad"),
	rowHover:           style.RGBA(0, 0, 0, 0.04),
	rowPressed:         style.RGBA(0, 0, 0, 0.07),
	rowSelected:        style.Hex("#ffffff"),
	rowSelectedPressed: style.Hex("#f2f2f5"),
	card:               style.Hex("#ffffff"),
	chip:               style.RGBA(0, 0, 0, 0.045),
	control:            style.Hex("#ffffff"),
	controlHover:       style.Hex("#f7f7f9"),
	divider:            style.RGBA(0, 0, 0, 0.06),
	accent:             style.Hex("#007aff"),
	attention:          style.Hex("#c27b0f"),
	danger:             style.Hex("#d93a35"),
}

var darkPalette = palette{
	dark:               true,
	text:               style.Hex("#ececf0"),
	textMuted:          style.Hex("#a9a9b4"),
	textFaint:          style.Hex("#83838f"),
	rowHover:           style.RGBA(255, 255, 255, 0.05),
	rowPressed:         style.RGBA(255, 255, 255, 0.09),
	rowSelected:        style.RGBA(255, 255, 255, 0.10),
	rowSelectedPressed: style.RGBA(255, 255, 255, 0.15),
	card:               style.Hex("#232328"),
	chip:               style.RGBA(255, 255, 255, 0.07),
	control:            style.Hex("#404047"),
	controlHover:       style.Hex("#4a4a52"),
	divider:            style.RGBA(255, 255, 255, 0.07),
	accent:             style.Hex("#0a84ff"),
	attention:          style.Hex("#f0a33a"),
	danger:             style.Hex("#ff6961"),
}

// channelHues 返回频段标签用的紫色和青色。
func channelHues(pal *palette) (purple, teal style.Color) {
	purple = style.Hex("#8b7bd8")
	teal = style.Hex("#5f9e94")
	if pal.dark {
		purple = style.Hex("#a99bf0")
		teal = style.Hex("#7fc4b8")
	}
	return purple, teal
}

// paletteFor 在视图构建时读取一次主题；主题变化会重建窗口视图。
func paletteFor() *palette {
	c := ui.Current()
	dark := ui.Untrack(func() bool { return c.Theme().Dark })
	if dark {
		return &darkPalette
	}
	return &lightPalette
}

// applyTheme 把 Kero 的强调色和去边框风格带进 MyGo 的控件主题，
// 让焦点环、选择色等与整体一致。
func applyTheme(p *palette) {
	c := ui.Current()
	t := *ui.Untrack(func() *ui.Theme { return c.Theme() })
	t.Accent = p.accent
	t.Selection = p.accent.Alpha(0.25)
	t.Border = style.Transparent
	t.Surface = p.card
	t.SurfaceHover = p.card.Mix(p.text, 0.04)
	t.SurfacePressed = p.card.Mix(p.text, 0.06)
	c.SetTheme(&t)
}

// backdrop 返回 Kero「petal」主题的全窗渐变底色与右上角的柔光。
func backdrop(p *palette) (base, glow ui.LinearGradient) {
	if p.dark {
		return gradient(180, "#240f1d", "#26111a", "#271610"),
			glowOf(style.RGBA(142, 58, 110, 0.30))
	}
	return gradient(180, "#ebe0f3", "#f3e7f1", "#f7eee4", "#f6efcf"),
		glowOf(style.RGBA(247, 220, 241, 0.75))
}

func gradient(angle float32, hexes ...string) ui.LinearGradient {
	stops := make([]ui.GradientStop, len(hexes))
	for i, h := range hexes {
		stops[i] = ui.GradientStop{Color: style.Hex(h), At: float32(i) / float32(len(hexes)-1)}
	}
	return ui.LinearGradient{Angle: angle, Oklab: true, Stops: stops}
}

func glowOf(c style.Color) ui.LinearGradient {
	return ui.LinearGradient{Angle: 225, Oklab: true, Stops: []ui.GradientStop{
		{Color: c, At: 0},
		{Color: c.Alpha(0), At: 0.5},
	}}
}

// paned 是内容卡片在大底色上的描边：浅色为发丝线加内阴影，
// 深色为受光边缘加柔和投影，与 Kero 的卡片一致。
func paned(e ui.Element, p *palette) ui.Element {
	if p.dark {
		return raised(e, p)
	}
	return e.Style(
		style.BorderWidth(0.5),
		style.BorderColor(style.RGBA(0, 0, 0, 0.106)),
		style.Shadow(style.BoxShadow{
			X: 0, Y: 0, Blur: 0, Spread: 0.5,
			Color: style.RGBA(0, 0, 0, 0.063), Inset: true,
		}),
	)
}

// raised 把表面从底色上抬起一点：选中的侧边栏行、按钮。
func raised(e ui.Element, p *palette) ui.Element {
	if p.dark {
		return e.Style(
			style.BorderWidth(1),
			style.BorderColor(p.text.Alpha(0.12)),
			ui.BorderGradient(ui.LinearGradient{
				Angle: 180,
				From:  p.text.Alpha(0.18),
				To:    p.text.Alpha(0.06),
			}),
			style.Shadow(
				style.BoxShadow{X: 0, Y: 1, Blur: 1, Color: style.RGBA(0, 0, 0, 0.20)},
				style.BoxShadow{X: 0, Y: 2, Blur: 2, Spread: -1, Color: style.RGBA(0, 0, 0, 0.20)},
				style.BoxShadow{X: 0, Y: 4, Blur: 6, Spread: -3, Color: style.RGBA(0, 0, 0, 0.24)},
			),
		)
	}
	return e.Style(style.Shadow(
		style.BoxShadow{X: 0, Y: 1, Blur: 2, Color: style.RGBA(0, 0, 0, 0.07)},
		style.BoxShadow{X: 0, Y: 1, Blur: 6, Color: style.RGBA(0, 0, 0, 0.035)},
	))
}

// chosen 抬起侧边栏中选中的行：浅色是一圈更暗的环和极浅的阴影，
// 深色则同 raised。
func chosen(e ui.Element, p *palette) ui.Element {
	if p.dark {
		return raised(e, p)
	}
	return e.Style(style.Shadow(
		style.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 0.5, Color: style.RGBA(0, 0, 0, 0.06)},
		style.BoxShadow{X: 0, Y: 0.5, Blur: 2, Color: style.RGBA(0, 0, 0, 0.05)},
	))
}

// pressScale 在按下时缩小元素，松开后弹回。1.0 的过渡从当前值
// 继续，快速连点也不会跳变。
func pressScale(e ui.Element, _ bool, amount float32) ui.Element {
	return e.Style(
		style.Pressed(style.Scale(amount)),
		ui.Animate(&ui.Transition{Animation: pressSpring, Pose: true}),
	)
}

// swapEnter 返回内容切换时的进入样式：从下方轻轻浮入。只有逻辑上
// 换了一页或一屏时才传 true——保留模式的 Dynamic 每次版本更新都会
// 替换内部元素，若每次都带 Enter，刷新进度之类的重建也会重播动画。
func swapEnter(enter bool) style.Attr {
	if !enter {
		return style.Attr{}
	}
	return style.Enter(style.Opacity(0), style.Y(6))
}

// contentSwap 用淡入替换一块内容。旧内容在同一帧让位，新内容从下方
// 轻轻浮入，避免两页文字在过渡中叠在一起；输入不会被锁住。
func contentSwap(key string, enter bool, fn func()) {
	e := ui.Column().Key(key).Style(
		style.Grow(1), style.MinHeight(0), style.MinWidth(0),
		swapEnter(enter),
		ui.Animate(&ui.Transition{Animation: pageSpring, Pose: true, Opacity: true}),
	)
	e.Children(fn)
}
