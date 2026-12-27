// Package lyrics implements molow's synced lyrics view, anti-jitter clock,
// 60 Hz quality word-sweep karaoke, translation tier, and SwitchLyricsModal.
package lyrics

import (
	"math"
	"strings"

	"kasaw/internal/lyrics"
)

// Timing constants matching molow frontend/src/lib/lyric-clock.ts.
const (
	ClockJitterHoldMs = 250.0
	LineJitterHoldMs  = 80.0
	GlideMs           = 700.0
	UserScrollIdleMs  = 2000.0
	SeekHoldExpireMs  = 1500.0
)

// Clock tracks smooth free-running playback time between backend snapshots
// without letting slight snapshot jitter flicker active words backwards.
type Clock struct {
	TrackRef   string
	BaseMs     float64
	AtMs       float64
	Playing    bool
	OffsetMs   float64
	SeekHoldMs float64 // >= 0 while waiting for engine seek to land
	SeekSetAt  float64 // wall clock ms when SeekHoldMs was armed

	lastLineIdx int
	lastLineAt  float64
}

// Now returns the current lyric clock position in milliseconds.
func (c *Clock) Now(wallNowMs float64) float64 {
	if c.SeekHoldMs >= 0 {
		if wallNowMs-c.SeekSetAt > SeekHoldExpireMs {
			c.SeekHoldMs = -1
		} else {
			return c.SeekHoldMs - c.OffsetMs
		}
	}
	raw := c.BaseMs
	if c.Playing && wallNowMs > c.AtMs {
		raw += wallNowMs - c.AtMs
	}
	return raw - c.OffsetMs
}

// HoldSeek pins the lyric clock at targetMs after a click-to-seek until
// the backend snapshot catches up within 750ms (or SeekHoldExpireMs elapses).
func (c *Clock) HoldSeek(trackRef string, targetMs, wallNowMs float64) {
	c.TrackRef = trackRef
	c.SeekHoldMs = targetMs
	c.SeekSetAt = wallNowMs
	c.BaseMs = targetMs
	c.AtMs = wallNowMs
}

// Reanchor updates the clock from a backend snapshot, holding position when a
// playing track reports a tiny backward jitter (<= 250ms).
func (c *Clock) Reanchor(trackRef string, snapPosMs float64, playing bool, wallNowMs float64) {
	if trackRef != c.TrackRef {
		c.TrackRef = trackRef
		c.BaseMs = snapPosMs
		c.AtMs = wallNowMs
		c.Playing = playing
		c.SeekHoldMs = -1
		c.lastLineIdx = -1
		c.lastLineAt = 0
		return
	}
	if c.SeekHoldMs >= 0 {
		if math.Abs(snapPosMs-c.SeekHoldMs) < 750 || wallNowMs-c.SeekSetAt > SeekHoldExpireMs {
			c.SeekHoldMs = -1
		} else {
			c.Playing = playing
			c.BaseMs = c.SeekHoldMs
			c.AtMs = wallNowMs
			return
		}
	}
	prevNow := c.BaseMs
	if c.Playing && wallNowMs > c.AtMs {
		prevNow += wallNowMs - c.AtMs
	}
	if playing && c.Playing && snapPosMs < prevNow && (prevNow-snapPosMs) <= ClockJitterHoldMs {
		c.BaseMs = prevNow
		c.AtMs = wallNowMs
		return
	}
	c.BaseMs = snapPosMs
	c.AtMs = wallNowMs
	c.Playing = playing
}

// ActiveLineAt returns the latest timed line at or before clockMs, applying
// an 80ms boundary hold to avoid flickering backwards. Defaults to 0 when
// lines is non-empty (matching molow lyric-clock.ts).
func (c *Clock) ActiveLineAt(lines []lyrics.Line, clockMs float64) int {
	if len(lines) == 0 {
		c.lastLineIdx = -1
		c.lastLineAt = clockMs
		return -1
	}
	idx := 0
	for i, l := range lines {
		if l.TimeMs >= 0 && float64(l.TimeMs) <= clockMs {
			idx = i
		}
	}
	if idx < c.lastLineIdx && c.lastLineIdx >= 0 && c.lastLineIdx < len(lines) {
		prevStart := float64(lines[c.lastLineIdx].TimeMs)
		if prevStart-clockMs <= LineJitterHoldMs && clockMs >= prevStart-LineJitterHoldMs {
			return c.lastLineIdx
		}
	}
	c.lastLineIdx = idx
	c.lastLineAt = clockMs
	return idx
}

// InstrumentalNoteProgress returns [0..1] progress across an instrumental gap
// from lines[active].TimeMs to the next non-instrumental timed line (matching
// molow lyric-clock.ts instrumentalNoteProgress).
func InstrumentalNoteProgress(lines []lyrics.Line, active int, clockMs float64) float32 {
	if active < 0 || active >= len(lines) {
		return 0
	}
	cur := lines[active]
	if cur.TimeMs < 0 {
		return 0
	}
	var nextStart int64 = -1
	for i := active + 1; i < len(lines); i++ {
		tr := strings.TrimSpace(lines[i].Text)
		if lines[i].TimeMs >= 0 && tr != "♪" && tr != "" {
			nextStart = lines[i].TimeMs
			break
		}
	}
	if nextStart <= cur.TimeMs {
		return 1
	}
	if clockMs <= float64(cur.TimeMs) {
		return 0
	}
	if clockMs >= float64(nextStart) {
		return 1
	}
	return float32((clockMs - float64(cur.TimeMs)) / float64(nextStart-cur.TimeMs))
}

// NextWakeMs returns 0 when a word on the active line is currently sweeping or an
// instrumental gap is active, ms until the next word/line boundary, or -1 if done.
func NextWakeMs(lines []lyrics.Line, activeIdx int, clockMs float64) float64 {
	nextMs := math.Inf(1)
	if activeIdx >= 0 && activeIdx < len(lines) {
		line := lines[activeIdx]
		if strings.TrimSpace(line.Text) == "♪" {
			return 0
		}
		for _, w := range line.Words {
			start := float64(w.StartMs)
			end := float64(w.EndMs)
			if start <= clockMs && clockMs < end {
				return 0
			}
			if start > clockMs && start-clockMs < nextMs {
				nextMs = start - clockMs
			}
		}
	}
	for i := activeIdx + 1; i < len(lines); i++ {
		t := float64(lines[i].TimeMs)
		if t >= 0 && t > clockMs {
			if t-clockMs < nextMs {
				nextMs = t - clockMs
			}
			break
		}
	}
	if math.IsInf(nextMs, 1) {
		return -1
	}
	return nextMs
}
