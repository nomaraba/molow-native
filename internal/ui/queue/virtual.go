// Package queue implements molow's QueueWindow and AlbumPlayerQueue drawers,
// virtualized row slicing, Up Next / AutoMix, 150ms hold-drag reorder with
// hysteresis, multi-select collapse/expand, and the floating SelectionBar.
package queue

const (
	RowHeight   float32 = 52
	RowGap      float32 = 2
	RowStep     float32 = RowHeight + RowGap // 54px
	Overscan            = 5
)

// VirtualRange describes the inclusive-exclusive window of visible queue rows
// and the top/bottom spacer heights.
type VirtualRange struct {
	Start     int
	End       int
	TopPad    float32
	BottomPad float32
}

// ComputeVirtualRange calculates which rows to mount inside a virtualized list.
func ComputeVirtualRange(scrollTop, viewportH float32, total int, rowStep float32, overscan int) VirtualRange {
	if total <= 0 {
		return VirtualRange{}
	}
	if rowStep <= 0 {
		rowStep = RowStep
	}
	if overscan < 0 {
		overscan = 0
	}
	if scrollTop < 0 {
		scrollTop = 0
	}
	start := int(scrollTop/rowStep) - overscan
	if start < 0 {
		start = 0
	}
	visibleCount := int(viewportH/rowStep) + 1
	end := int(scrollTop/rowStep) + visibleCount + overscan
	if end > total {
		end = total
	}
	if end < start {
		end = start
	}
	return VirtualRange{
		Start:     start,
		End:       end,
		TopPad:    float32(start) * rowStep,
		BottomPad: float32(total-end) * rowStep,
	}
}

// RowScrollTopForCenter returns the scroll offset that vertically centers row index.
func RowScrollTopForCenter(index int, viewportH, rowStep float32, total int) float32 {
	if total <= 0 || index < 0 {
		return 0
	}
	if rowStep <= 0 {
		rowStep = RowStep
	}
	center := float32(index)*rowStep + rowStep/2 - viewportH/2
	maxScroll := float32(total)*rowStep - viewportH
	if maxScroll < 0 {
		maxScroll = 0
	}
	if center < 0 {
		return 0
	}
	if center > maxScroll {
		return maxScroll
	}
	return center
}
