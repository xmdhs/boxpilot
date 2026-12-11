package app

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	sidebarWidth          float32 = 232
	compactBreakpoint     float32 = 720
	pagePadding           float32 = 24
	pageGap               float32 = 18
	scrollbarGutter       float32 = 12
	actionBreakpoint      float32 = 600
	overviewCardWidth     float32 = 300
	groupItemDesktopWidth float32 = 170
	groupItemCompactWidth float32 = 140
)

func groupItemMinWidth(windowWidth float32) float32 {
	if windowWidth <= compactBreakpoint {
		return groupItemCompactWidth
	}
	return groupItemDesktopWidth
}

// 页面操作区统一按壳层分配的内容宽度决定是否堆叠，网格则交给弹性布局实际换行。
func pageContentWidth() float32 {
	width := ui.Current().Size().Get().Width
	if width > compactBreakpoint {
		width -= sidebarWidth
	}
	return max(0, width-2*pagePadding)
}

func narrowPage() bool { return pageContentWidth() < actionBreakpoint }

// pageHeader 包裹页面顶部固定操作区，保留与内容区一致的左右和顶部留白。
func pageHeader(body func()) {
	ui.Column().Style(
		style.Width(style.Fill),
		style.NoShrink(true),
		style.Padding(pagePadding, pagePadding, pageGap, pagePadding),
		style.Gap(pageGap),
	).Children(body)
}

// pageScroll 让滚动视口贴紧窗口边缘（滚动条紧贴右侧窗口边），同时把页面留白放在滚动内容内部，避免滚动条遮挡卡片或文字。
func pageScroll(gap float32, paddedTop bool, body func()) {
	top := float32(0)
	if paddedTop {
		top = pagePadding
	}
	ui.ScrollView().Style(style.Grow(1), style.Width(style.Fill), style.MinHeight(0)).Children(func() {
		ui.Column().Style(
			style.Width(style.Fill),
			style.Gap(gap),
			style.Padding(top, pagePadding, pagePadding, pagePadding),
		).Children(body)
	})
}
