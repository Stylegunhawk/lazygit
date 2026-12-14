package helpers

import (
	"maps"
	"time"

	"github.com/jesseduffield/lazycore/pkg/boxlayout"
	"github.com/jesseduffield/lazygit/pkg/config"
	"github.com/jesseduffield/lazygit/pkg/gocui"
)

// minStackedSidePanelHeight is the smallest height that dragging a boundary
// between two side panels leaves either of them: just the frame, so that the
// title stays visible.
const minStackedSidePanelHeight = 2

// sidePanelStackResize is the part of SidePanelResizeHelper that lets the user
// resize the side panels that are stacked one above the other, by dragging the
// bottom edge of one of them. Only the bottom edge counts as the boundary: the
// top edge of the panel below holds its tab titles, which the user clicks to
// switch tabs.
type sidePanelStackResize struct {
	// The boundaries as of the last layout; empty if the side panels aren't
	// stacked, or are squashed because the screen is too low
	boundaries []*stackBoundary
	layout     config.SidePanelLayout
	// The height of each side window as of the last layout
	heights map[string]int

	// The index of the boundary that the pointer hovers over or drags; -1 if
	// none
	active   int
	dragging bool

	// The heights of all side windows when the drag started, and the layout
	// they are for
	heightsBeforeDrag map[string]int
	dragLayout        config.SidePanelLayout
	// The first row of the window above the dragged boundary, and the combined
	// height of the two windows next to it, as of the start of the drag
	aboveY0, pairHeight int
	// The height of the window above that the drag has set; 0 if the drag
	// hasn't changed it yet
	dragHeight int

	// When the user last pressed the mouse button on a boundary without
	// dragging it; zero if the press doesn't count towards a double click
	lastClickTime time.Time
}

type stackBoundary struct {
	// The window above the boundary, whose bottom edge it is, and the one below
	above, below          string
	aboveView, belowView  *gocui.View
	aboveDims, belowDims  boxlayout.Dimensions
	row, startCol, endCol int
}

func (self *stackBoundary) contains(x, y int) bool {
	return y == self.row && x >= self.startCol && x <= self.endCol
}

func (self *sidePanelStackResize) isActive() bool {
	return self.active >= 0 && self.active < len(self.boundaries)
}

func (self *sidePanelStackResize) boundaryAt(x, y int) int {
	for i, boundary := range self.boundaries {
		if boundary.contains(x, y) {
			return i
		}
	}
	return -1
}

// findStackBoundaries finds the boundaries between the side panels. There are
// none unless all side windows are visible and stacked one directly above the
// other. A panel that is only one row high, as when the side panels are
// squashed, has no boundary below it, because its only row holds its title.
func (self *SidePanelResizeHelper) findStackBoundaries(
	windowDimensions map[string]boxlayout.Dimensions,
	arrangement SidePanelArrangement,
	hasArrangement bool,
) {
	stack := &self.stack
	stack.boundaries = nil
	if !hasArrangement || !arrangement.HasHeightsLayout {
		return
	}
	stack.layout = arrangement.HeightsLayout

	windows := self.windowHelper.SideWindows()
	views := self.visibleWindowViews(windowDimensions, windows)
	if len(windows) < 2 || len(views) != len(windows) {
		return
	}
	for i := 0; i+1 < len(views); i++ {
		if views[i+1].dimensions.Y0 != views[i].dimensions.Y1+1 {
			return
		}
	}

	stack.heights = map[string]int{}
	for i, view := range views {
		stack.heights[windows[i]] = view.dimensions.Y1 - view.dimensions.Y0 + 1
	}
	for i := 0; i+1 < len(views); i++ {
		above, below := views[i], views[i+1]
		if above.dimensions.Y1 == above.dimensions.Y0 {
			continue
		}
		stack.boundaries = append(stack.boundaries, &stackBoundary{
			above:     windows[i],
			below:     windows[i+1],
			aboveView: above.view,
			belowView: below.view,
			aboveDims: above.dimensions,
			belowDims: below.dimensions,
			row:       above.dimensions.Y1,
			// Leave out the corners, which belong to the boundary with the
			// main view if the side panels are left of it
			startCol: above.dimensions.X0 + 1,
			endCol:   above.dimensions.X1 - 1,
		})
	}
}

func (self *SidePanelResizeHelper) updateStackHovering() {
	stack := &self.stack
	if stack.dragging {
		return
	}
	stack.active = -1
	if self.pointerKnown && !self.hovering && !self.confirmationHelper.IsPopupPanelFocused() {
		stack.active = stack.boundaryAt(self.pointerX, self.pointerY)
	}
}

func (self *SidePanelResizeHelper) onStackPress(ev gocui.MouseEvent) bool {
	stack := &self.stack
	if self.confirmationHelper.IsPopupPanelFocused() {
		return false
	}
	index := stack.boundaryAt(ev.X, ev.Y)
	if index < 0 {
		return false
	}

	self.pointerKnown = true
	self.pointerX, self.pointerY = ev.X, ev.Y

	if !stack.lastClickTime.IsZero() && ev.When.Sub(stack.lastClickTime) < gocui.DOUBLE_CLICK_THRESHOLD {
		stack.lastClickTime = time.Time{}
		self.resetStackHeights(stack.layout)
		return true
	}

	boundary := stack.boundaries[index]
	heights := maps.Clone(stack.heights)

	stack.active = index
	stack.dragging = true
	stack.heightsBeforeDrag = heights
	stack.dragLayout = stack.layout
	stack.aboveY0 = boundary.aboveDims.Y0
	stack.pairHeight = heights[boundary.above] + heights[boundary.below]
	stack.dragHeight = 0
	stack.lastClickTime = ev.When
	return true
}

func (self *SidePanelResizeHelper) onStackDrag(ev gocui.MouseEvent) bool {
	stack := &self.stack
	if !stack.dragging {
		return false
	}

	self.pointerX, self.pointerY = ev.X, ev.Y
	if !stack.isActive() || stack.layout != stack.dragLayout {
		// The layout changed under the drag. Ignore the rest of the gesture.
		return true
	}

	boundary := stack.boundaries[stack.active]
	height := min(
		max(ev.Y-stack.aboveY0+1, minStackedSidePanelHeight),
		stack.pairHeight-minStackedSidePanelHeight,
	)
	currentHeight := stack.heightsBeforeDrag[boundary.above]
	if stack.dragHeight != 0 {
		currentHeight = stack.dragHeight
	}
	if height == currentHeight {
		return true
	}

	stack.dragHeight = height
	stack.lastClickTime = time.Time{}
	heights := maps.Clone(stack.heightsBeforeDrag)
	heights[boundary.above] = height
	heights[boundary.below] = stack.pairHeight - height
	self.setStackHeights(stack.dragLayout, heights)
	return true
}

func (self *SidePanelResizeHelper) onStackRelease(ev gocui.MouseEvent) bool {
	stack := &self.stack
	if !stack.dragging {
		return false
	}

	stack.dragging = false
	self.pointerX, self.pointerY = ev.X, ev.Y
	self.updateHovering()

	if stack.dragHeight != 0 {
		layout, heights := stack.dragLayout, self.c.State().GetSidePanelHeights()[stack.dragLayout]
		self.c.UpdateAppState(func(state *config.AppState) {
			if state.SidePanelHeights == nil {
				state.SidePanelHeights = map[config.SidePanelLayout]map[string]int{}
			}
			state.SidePanelHeights[layout] = heights
		})
	}
	return true
}

// resetStackHeights forgets the heights that the user set for the given layout,
// so that the configured sizing applies again.
func (self *SidePanelResizeHelper) resetStackHeights(layout config.SidePanelLayout) {
	self.setStackHeights(layout, nil)
	self.c.UpdateAppState(func(state *config.AppState) {
		delete(state.SidePanelHeights, layout)
	})
}

func (self *SidePanelResizeHelper) setStackHeights(layout config.SidePanelLayout, heights map[string]int) {
	heightsByLayout := maps.Clone(self.c.State().GetSidePanelHeights())
	if heightsByLayout == nil {
		heightsByLayout = map[config.SidePanelLayout]map[string]int{}
	}
	if len(heights) == 0 {
		delete(heightsByLayout, layout)
	} else {
		heightsByLayout[layout] = heights
	}
	self.c.State().SetSidePanelHeights(heightsByLayout)
}

func (self *SidePanelResizeHelper) highlightStackBoundary() {
	if !self.stack.isActive() {
		return
	}
	boundary := self.stack.boundaries[self.stack.active]
	boundary.aboveView.EdgeHighlight = self.highlightForEdge(gocui.EdgeBottom)
	boundary.belowView.EdgeHighlight = self.highlightForEdge(gocui.EdgeTop)
}
