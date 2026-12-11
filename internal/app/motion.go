package app

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	// 快启缓停的减速曲线，适合页面和局部内容入场。
	easeDecelerate = ui.CubicBezier(0.22, 1, 0.36, 1)
	// 干脆利落的加速曲线，适合弹窗与抽屉退场。
	easeAccelerate = ui.CubicBezier(0.4, 0, 1, 1)
)

// 仅对交互状态做 Oklab 颜色过渡，避免悬停或数据刷新带动布局，同时避免 sRGB 插值发灰。
var interactionTransition = ui.Animate(&ui.Transition{
	Animation: ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut, Oklab: true},
	Colors:    true,
})

// 策略组内容展开/收起时先让旧视图快速退场再入场（AfterExits），避免节点卡片与圆点行重叠残影。
var groupContentTransition = s.Of(
	s.Enter(s.Y(4), s.Opacity(0)),
	s.Exit(s.Y(-3), s.Opacity(0)),
	ui.Animate(&ui.Transition{
		Animation:    ui.Animation{Duration: 160 * time.Millisecond, Ease: easeDecelerate},
		ExitDuration: 90 * time.Millisecond,
		ExitEase:     easeAccelerate,
		AfterExits:   true,
		Colors:       true,
		Opacity:      true,
		Pose:         true,
	}),
)

// 页面只播放入场动画，切换时不保留旧页面，也不延迟新页面的操作。
var pageTransition = s.Of(
	s.Enter(s.Y(6), s.Opacity(0)),
	ui.Animate(&ui.Transition{
		Animation: ui.Animation{Duration: 180 * time.Millisecond, Ease: easeDecelerate},
		Colors:    true,
		Opacity:   true,
		Pose:      true,
	}),
)

// 遮罩退场时长与抽屉/弹窗一致，避免遮罩先消失导致面板退场被截断。
var overlayTransition = s.Of(
	s.Enter(s.Opacity(0)),
	s.Exit(s.Opacity(0)),
	ui.Animate(&ui.Transition{
		Animation:    ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut},
		ExitDuration: 140 * time.Millisecond,
		ExitEase:     ui.EaseIn,
		Colors:       true,
		Opacity:      true,
	}),
)

// 弹窗使用无回弹弹簧入场（中途打断可衔接速度）并补齐对称退场，避免关闭时面板瞬间消失。
var dialogPanelTransition = s.Of(
	s.Enter(s.Scale(0.96), s.Y(6), s.Opacity(0)),
	s.Exit(s.Scale(0.97), s.Opacity(0)),
	ui.Animate(&ui.Transition{
		Animation:    ui.Animation{Spring: ui.SpringOptions{Duration: 180 * time.Millisecond, Bounce: 0}},
		ExitDuration: 120 * time.Millisecond,
		ExitEase:     easeAccelerate,
		Colors:       true,
		Opacity:      true,
		Pose:         true,
	}),
)

// MyGo 的 Transition 会跟随系统 ReduceMotion 设置，将位移和缩放降级为原地淡入淡出。
func animateDialog(back, panel ui.Element) {
	back.Style(overlayTransition)
	panel.Style(dialogPanelTransition)
}

func drawerTransition(x float32) s.Attr {
	return s.Of(
		s.Enter(s.X(x), s.Opacity(0)),
		s.Exit(s.X(x), s.Opacity(0)),
		ui.Animate(&ui.Transition{
			Animation:    ui.Animation{Spring: ui.SpringOptions{Duration: 190 * time.Millisecond, Bounce: 0}},
			ExitDuration: 140 * time.Millisecond,
			ExitEase:     easeAccelerate,
			Colors:       true,
			Opacity:      true,
			Pose:         true,
		}),
	)
}

func navigationDrawerTransition() s.Attr {
	return s.Of(
		s.Enter(s.TranslatePercent(-100, 0)),
		s.Exit(s.TranslatePercent(-100, 0)),
		ui.Animate(&ui.Transition{
			Animation:    ui.Animation{Spring: ui.SpringOptions{Duration: 200 * time.Millisecond, Bounce: 0}},
			ExitDuration: 140 * time.Millisecond,
			ExitEase:     easeAccelerate,
			Colors:       true,
			Pose:         true,
		}),
	)
}
