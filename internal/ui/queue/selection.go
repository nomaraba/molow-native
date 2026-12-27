package queue

import (
	"slices"
	"sort"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"kasaw/internal/ui/theme"
)

// Selection tracks multi-selected queue row refs with Shift+LMB range and
// Ctrl/Cmd+LMB toggle semantics matching molow track-selection.ts.
type Selection struct {
	Refs   *ui.Signal[[]string]
	Anchor int
}

// NewSelection allocates a Selection store.
func NewSelection() *Selection {
	return &Selection{
		Refs:   ui.NewSignalFunc([]string(nil), slices.Equal),
		Anchor: -1,
	}
}

func (sel *Selection) Count() int {
	return len(sel.Refs.Get())
}

func (sel *Selection) PeekCount() int {
	return len(sel.Refs.Peek())
}

func (sel *Selection) Contains(ref string) bool {
	for _, r := range sel.Refs.Get() {
		if r == ref {
			return true
		}
	}
	return false
}

func (sel *Selection) PeekContains(ref string) bool {
	for _, r := range sel.Refs.Peek() {
		if r == ref {
			return true
		}
	}
	return false
}

// Toggle toggles a single ref (Ctrl/Cmd+LMB) and sets Anchor to idx.
func (sel *Selection) Toggle(ref string, idx int) {
	cur := sel.Refs.Peek()
	out := make([]string, 0, len(cur)+1)
	found := false
	for _, r := range cur {
		if r == ref {
			found = true
			continue
		}
		out = append(out, r)
	}
	if !found {
		out = append(out, ref)
	}
	sel.Anchor = idx
	sel.Refs.Set(out)
}

// Pick matches molow TrackSelection.pick(index, toggle, extend):
//   - toggle=false clears prior selection before applying the pick.
//   - extend=true with Anchor>=0 selects the inclusive range [Anchor..idx].
//   - otherwise sets Anchor=idx and toggles idx inside the working set.
func (sel *Selection) Pick(allRefs []string, idx int, toggle, extend bool) {
	if idx < 0 || idx >= len(allRefs) {
		return
	}
	set := make(map[string]bool)
	if toggle {
		for _, r := range sel.Refs.Peek() {
			set[r] = true
		}
	}
	if extend && sel.Anchor >= 0 && sel.Anchor < len(allRefs) {
		lo, hi := sel.Anchor, idx
		if lo > hi {
			lo, hi = hi, lo
		}
		for i := lo; i <= hi; i++ {
			set[allRefs[i]] = true
		}
	} else {
		sel.Anchor = idx
		ref := allRefs[idx]
		if set[ref] {
			delete(set, ref)
		} else {
			set[ref] = true
		}
	}
	out := make([]string, 0, len(set))
	for _, r := range allRefs {
		if set[r] {
			out = append(out, r)
		}
	}
	sel.Refs.Set(out)
}

// SelectedIndices returns sorted ascending indices of currently selected refs within allRefs.
func (sel *Selection) SelectedIndices(allRefs []string) []int {
	cur := sel.Refs.Peek()
	if len(cur) == 0 {
		return nil
	}
	set := make(map[string]bool, len(cur))
	for _, r := range cur {
		set[r] = true
	}
	var out []int
	for i, r := range allRefs {
		if set[r] {
			out = append(out, i)
		}
	}
	sort.Ints(out)
	return out
}

// SetIndices replaces selection with the given indices inside allRefs.
func (sel *Selection) SetIndices(allRefs []string, indices []int) {
	out := make([]string, 0, len(indices))
	for _, i := range indices {
		if i >= 0 && i < len(allRefs) {
			out = append(out, allRefs[i])
		}
	}
	if len(indices) > 0 {
		sel.Anchor = indices[0]
	} else {
		sel.Anchor = -1
	}
	sel.Refs.Set(out)
}

func (sel *Selection) Clear() {
	sel.Anchor = -1
	sel.Refs.Set(nil)
}

// SelectionBar renders molow's floating bottom-center pill shown when >1 row is selected.
func SelectionBar(sel *Selection, bottomOffset float32, onRemove func(refs []string)) {
	ui.Show(func() bool { return sel != nil && sel.Count() > 1 }, func() {
		ui.Row().Style(
			s.Position(s.Absolute),
			s.Bottom(bottomOffset),
			s.Left(0),
			s.Right(0),
			s.Justify(s.Center),
			s.ZIndex(35),
		).Children(func() {
			ui.Row().Style(
				s.Padding(6, 8),
				s.Gap(8),
				s.Radius(24),
				s.Background(theme.Colors.Surface),
				s.BorderWidth(1),
				s.BorderColor(theme.Colors.Line),
				s.Shadow(theme.ShadowMenu[0], theme.ShadowMenu[1:]...),
				s.Align(s.Center),
			).Children(func() {
				ui.Text(func() string {
					return strconv.Itoa(sel.Count()) + " selected"
				}).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(theme.Colors.Fg), s.Padding(0, 6))

				if onRemove != nil {
					ui.ButtonBase().
						Label("Remove selected from queue").
						OnClick(func() {
							refs := sel.Refs.Peek()
							sel.Clear()
							onRemove(refs)
						}).
						Style(s.Height(28), s.Padding(0, 10), s.Radius(14), s.Background(theme.Colors.Danger), s.Align(s.Center), s.Cursor(s.CursorPointer)).
						Children(func() {
							ui.Text("Remove").Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(s.Hex("#ffffff")))
						})
				}

				ui.ButtonBase().
					Label("Clear selection").
					OnClick(sel.Clear).
					Style(s.Width(28), s.Height(28), s.Radius(14), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(theme.Colors.Hover))).
					Children(func() {
						ui.Icon(theme.IconClose).Style(s.Width(14), s.Height(14), s.TextColor(theme.Colors.Muted))
					})
			})
		})
	})
}
