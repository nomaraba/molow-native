package queue

import (
	"math"
	"sort"
)

// Drag constants matching molow queue-drag.svelte.ts / vertical-reorder.ts.
const (
	DragHoldMs      = 150
	DragThresholdPx = 5.0
	DragMaxDriftX   = 10.0
)

// SlotBounds represents the static vertical position of a row slot.
type SlotBounds struct {
	Top    float32
	Height float32
}

// StepSlotDrag returns the new target slot index applying molow's hysteresis
// clamp(4, height*0.2, 12) around slot midpoints to prevent ping-pong jitter.
func StepSlotDrag(currentIdx int, pointerCenterY float32, slots []SlotBounds) int {
	if len(slots) == 0 {
		return 0
	}
	if currentIdx < 0 {
		currentIdx = 0
	}
	if currentIdx >= len(slots) {
		currentIdx = len(slots) - 1
	}

	curSlot := slots[currentIdx]
	hyst := curSlot.Height * 0.2
	if hyst < 4 {
		hyst = 4
	} else if hyst > 12 {
		hyst = 12
	}

	curMid := curSlot.Top + curSlot.Height/2
	bestIdx := currentIdx
	bestDist := float32(math.Abs(float64(pointerCenterY - curMid)))

	for i, s := range slots {
		if i == currentIdx {
			continue
		}
		mid := s.Top + s.Height/2
		dist := float32(math.Abs(float64(pointerCenterY - mid)))
		if dist+hyst < bestDist {
			bestDist = dist
			bestIdx = i
		}
	}
	return bestIdx
}

// CollapseSelectionForDrag returns the selected indices sorted ascending and the
// position of grabbedIdx within the non-selected compacted slice.
func CollapseSelectionForDrag(total int, selected []int, grabbedIdx int) (group []int, remaining []int, insertAt int) {
	selSet := make(map[int]bool, len(selected)+1)
	for _, idx := range selected {
		if idx >= 0 && idx < total {
			selSet[idx] = true
		}
	}
	if grabbedIdx >= 0 && grabbedIdx < total {
		selSet[grabbedIdx] = true
	}

	for i := 0; i < total; i++ {
		if selSet[i] {
			group = append(group, i)
		} else {
			if i < grabbedIdx {
				insertAt++
			}
			remaining = append(remaining, i)
		}
	}
	return group, remaining, insertAt
}

// ExpandSelectionAfterDrag builds the new contiguous index order when group
// (previously selected) is dropped at slot targetSlot in the collapsed list.
func ExpandSelectionAfterDrag(total int, group []int, targetSlot int) []int {
	selSet := make(map[int]bool, len(group))
	for _, idx := range group {
		if idx >= 0 && idx < total {
			selSet[idx] = true
		}
	}
	var rest []int
	var moved []int
	for i := 0; i < total; i++ {
		if selSet[i] {
			moved = append(moved, i)
		} else {
			rest = append(rest, i)
		}
	}
	if targetSlot < 0 {
		targetSlot = 0
	}
	if targetSlot > len(rest) {
		targetSlot = len(rest)
	}
	out := make([]int, 0, total)
	out = append(out, rest[:targetSlot]...)
	out = append(out, moved...)
	out = append(out, rest[targetSlot:]...)
	return out
}

// MoveSlice moves item at from to index to in a copy of items.
func MoveSlice[T any](items []T, from, to int) []T {
	if from < 0 || from >= len(items) || to < 0 || to >= len(items) || from == to {
		return append([]T(nil), items...)
	}
	out := append([]T(nil), items...)
	v := out[from]
	if from < to {
		copy(out[from:], out[from+1:to+1])
	} else {
		copy(out[to+1:], out[to:from])
	}
	out[to] = v
	return out
}

// SortedUnique returns sorted unique indices.
func SortedUnique(indices []int) []int {
	if len(indices) == 0 {
		return nil
	}
	cp := append([]int(nil), indices...)
	sort.Ints(cp)
	out := cp[:0]
	for _, v := range cp {
		if len(out) == 0 || out[len(out)-1] != v {
			out = append(out, v)
		}
	}
	return out
}
