package app

import (
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestPageMotionRespectsReducedMotionAndSettles(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		name := "normal"
		if reduced {
			name = "reduced"
		}
		t.Run(name, func(t *testing.T) {
			page := ui.NewSignal("first")
			tt := ui.NewTesterWith(func() {
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
					ui.DynamicOn(page.Get, func(p string) {
						ui.Box().Key(p).Style(s.Width(100), s.Height(80), s.Background(s.Hex("#007aff")), pageTransition).Label("page")
					})
				})
			}, 240, 180, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: reduced}})
			rest, ok := tt.Find("page")
			if !ok {
				t.Fatal("页面不存在")
			}
			page.Set("second")
			tt.Frame()
			start, ok := tt.Find("page")
			if !ok || start.W != rest.W || start.H != rest.H {
				t.Fatalf("入场动画改变了页面尺寸：rest=%+v start=%+v", rest, start)
			}
			if reduced && start != rest {
				t.Fatalf("减少动态效果时页面仍有位移：rest=%+v start=%+v", rest, start)
			}
			if !reduced && start.Y <= rest.Y {
				t.Fatalf("页面未从下方入场：rest=%+v start=%+v", rest, start)
			}
			tt.Advance(300 * time.Millisecond)
			end, ok := tt.Find("page")
			if !ok || end != rest {
				t.Fatalf("动画结束后页面未恢复布局位置：rest=%+v end=%+v", rest, end)
			}
			if tt.FrameRequested() {
				t.Fatal("动画结束后仍在请求刷新")
			}
		})
	}
}

func TestInteractionMotionOnlyAnimatesColors(t *testing.T) {
	selected := ui.NewSignal(false)
	tt := ui.NewTester(func() {
		ui.Box().Style(
			s.Width(func() s.Length {
				if selected.Get() {
					return s.Px(100)
				}
				return s.Px(80)
			}),
			s.Height(40),
			s.Background(func() s.Color {
				if selected.Get() {
					return s.Hex("#62ba46")
				}
				return s.Hex("#007aff")
			}),
			interactionTransition,
		).Label("control")
	}, 160, 80)
	before := tt.Image().RGBAAt(10, 10)
	selected.Set(true)
	tt.Frame()
	bounds, ok := tt.Find("control")
	if !ok || bounds.W != 100 {
		t.Fatalf("颜色过渡不应延迟尺寸更新：%+v", bounds)
	}
	tt.Advance(60 * time.Millisecond)
	middle := tt.Image().RGBAAt(10, 10)
	tt.Advance(120 * time.Millisecond)
	after := tt.Image().RGBAAt(10, 10)
	if middle == before || middle == after || after.R != 0x62 || after.G != 0xba || after.B != 0x46 {
		t.Fatalf("交互颜色未平滑过渡：before=%v middle=%v after=%v", before, middle, after)
	}
	if tt.FrameRequested() {
		t.Fatal("颜色过渡结束后仍在请求刷新")
	}
}

func TestAnimatedOverlaysRemainDismissible(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		for _, overlay := range []string{"navigation", "connection", "dialog"} {
			name := "normal/" + overlay
			if reduced {
				name = "reduced/" + overlay
			}
			t.Run(name, func(t *testing.T) {
				a := fixture(t)
				width := 1140
				if overlay == "navigation" {
					width = 600
				}
				tt := ui.NewTesterWith(a.view, float32(width), 780, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: reduced}})
				open := func() {
					switch overlay {
					case "navigation":
						if err := tt.Click("Toggle navigation"); err != nil {
							t.Fatalf("open navigation: %v", err)
						}
					case "connection":
						a.page.Set("connections")
						tt.Frame()
						if err := tt.Click("connection-1"); err != nil {
							t.Fatalf("open connection detail: %v", err)
						}
					case "dialog":
						a.dialog.errorText = "Test error"
						a.touchDialog()
						a.dialog.errorOpen.Set(true)
					}
					tt.Frame()
				}
				closed := func() bool {
					switch overlay {
					case "navigation":
						return !tt.HasText("Quit")
					case "connection":
						return !tt.HasText("Metadata")
					default:
						return !a.dialog.errorOpen.Peek()
					}
				}
				// 入场尚未结束就关闭，再立即打开，确保旧动画不影响新一轮交互。
				for range 2 {
					open()
					tt.Advance(50 * time.Millisecond)
					tt.Key(0, ui.KeyEscape)
					tt.Advance(300 * time.Millisecond)
					if !closed() {
						t.Fatal("动画期间 Escape 未能关闭浮层")
					}
				}
				if _, ok := tt.AccessByRole(ui.RoleDialog, ""); ok {
					t.Fatal("浮层关闭后仍在无障碍树中")
				}
				a.page.Set("settings")
				tt.Frame()
				if err := tt.Click("New Server"); err != nil || !a.server.open.Peek() {
					t.Fatalf("退出动画阻挡了设置页操作：err=%v dialog=%t", err, a.server.open.Peek())
				}
			})
		}
	}
}

func TestGroupContentTransitionWaitsForExitAndSettles(t *testing.T) {
	expanded := ui.NewSignal(true)
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Show(expanded.Get, func() {
				ui.Box().Key("expanded").Style(s.Width(100), s.Height(60), s.Background(s.Hex("#007aff")), groupContentTransition).Label("expanded")
			}, func() {
				ui.Box().Key("collapsed").Style(s.Width(100), s.Height(20), s.Background(s.Hex("#62ba46")), groupContentTransition).Label("collapsed")
			})
		})
	}, 200, 120)

	expanded.Set(false)
	tt.Frame()
	if !tt.FrameRequested() {
		t.Fatal("策略组切换未触发退场/入场动画")
	}
	// 退场 90ms + 入场 160ms = 250ms，300ms 后应完全静止。
	tt.Advance(300 * time.Millisecond)
	if _, ok := tt.Find("collapsed"); !ok {
		t.Fatal("收起后的内容未显示")
	}
	if tt.FrameRequested() {
		t.Fatal("策略组切换动画结束后仍在请求刷新")
	}
}

func TestDialogAndDrawerExitAnimationsSettle(t *testing.T) {
	for _, tc := range []struct {
		name string
		attr s.Attr
	}{
		{"dialog", dialogPanelTransition},
		{"drawer", drawerTransition(24)},
		{"nav-drawer", navigationDrawerTransition()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			open := ui.NewSignal(true)
			tt := ui.NewTester(func() {
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
					ui.Show(open.Get, func() {
						ui.Box().Key(tc.name).Style(s.Width(120), s.Height(80), s.Background(s.Hex("#007aff")), tc.attr).Label(tc.name)
					})
				})
			}, 240, 180)
			tt.Advance(350 * time.Millisecond)

			open.Set(false)
			tt.Frame()
			if !tt.FrameRequested() {
				t.Fatalf("%s 关闭时未触发退场动画", tc.name)
			}
			tt.Advance(200 * time.Millisecond)
			if tt.FrameRequested() {
				t.Fatalf("%s 退场动画结束后仍在请求刷新", tc.name)
			}
		})
	}
}
