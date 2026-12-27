package lyrics

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"kasaw/internal/lyrics"
)

var rtlRegex = regexp.MustCompile(`[\x{0591}-\x{07FF}\x{200F}\x{202B}\x{202E}\x{FB1D}-\x{FDFD}\x{FE70}-\x{FEFC}]`)

// Segment is one contiguous slice of a lyric line, optionally carrying word timings
// and rune offsets within line.Text.
type Segment struct {
	Text      string
	StartMs   int64
	EndMs     int64
	StartRune int
	EndRune   int
	Timed     bool
}

// IsRTL reports whether text contains right-to-left script codepoints.
func IsRTL(text string) bool {
	return rtlRegex.MatchString(text)
}

// SweepSegments splits line.Text into alternating timed word segments and
// untimed gap segments. If any word fails to match sequentially, it falls back
// to a single untimed segment containing line.Text.
func SweepSegments(line lyrics.Line) []Segment {
	if len(line.Words) == 0 {
		return []Segment{{Text: line.Text, StartRune: 0, EndRune: utf8.RuneCountInString(line.Text)}}
	}
	var out []Segment
	at := 0
	runeAt := 0
	for _, w := range line.Words {
		if strings.TrimSpace(w.Text) == "" {
			continue
		}
		idx := strings.Index(line.Text[at:], w.Text)
		if idx < 0 {
			return []Segment{{Text: line.Text, StartRune: 0, EndRune: utf8.RuneCountInString(line.Text)}}
		}
		matchStart := at + idx
		if matchStart > at {
			gap := line.Text[at:matchStart]
			gapRunes := utf8.RuneCountInString(gap)
			out = append(out, Segment{
				Text:      gap,
				StartRune: runeAt,
				EndRune:   runeAt + gapRunes,
			})
			runeAt += gapRunes
		}
		wRunes := utf8.RuneCountInString(w.Text)
		out = append(out, Segment{
			Text:      w.Text,
			StartMs:   w.StartMs,
			EndMs:     w.EndMs,
			StartRune: runeAt,
			EndRune:   runeAt + wRunes,
			Timed:     true,
		})
		runeAt += wRunes
		at = matchStart + len(w.Text)
	}
	if at < len(line.Text) {
		tail := line.Text[at:]
		tailRunes := utf8.RuneCountInString(tail)
		out = append(out, Segment{
			Text:      tail,
			StartRune: runeAt,
			EndRune:   runeAt + tailRunes,
		})
	}
	return out
}

// WordProgress returns [0..1] progress through a timed word.
func WordProgress(clockMs float64, startMs, endMs int64) float32 {
	if clockMs <= float64(startMs) {
		return 0
	}
	if endMs <= startMs || clockMs >= float64(endMs) {
		return 1
	}
	return float32((clockMs - float64(startMs)) / float64(endMs-startMs))
}

// WordOpacity maps [startMs, endMs] linearly to [0.30, 1.0].
func WordOpacity(clockMs float64, startMs, endMs int64) float32 {
	return 0.30 + 0.70*WordProgress(clockMs, startMs, endMs)
}

// HasMultiAgent reports whether a lyrics document contains distinct vocal agents.
func HasMultiAgent(lines []lyrics.Line) bool {
	seen := ""
	for _, l := range lines {
		a := strings.TrimSpace(l.Agent)
		if a == "" {
			continue
		}
		if seen == "" {
			seen = a
		} else if a != seen {
			return true
		}
	}
	return false
}

// LineAlign returns "left", "center", or "right" matching molow's agent rules.
func LineAlign(agent string, multiAgent bool) string {
	a := strings.TrimSpace(agent)
	switch a {
	case "", "v1":
		return "left"
	case "v1000", "v2000":
		if multiAgent {
			return "center"
		}
		return "left"
	default:
		return "right"
	}
}

// InstrumentalNotesLit returns how many of the 3 instrumental dots are lit [0..3].
func InstrumentalNotesLit(progress float32) int {
	lit := 0
	for _, th := range []float32{0.05, 0.33, 0.66} {
		if progress >= th {
			lit++
		}
	}
	return lit
}
