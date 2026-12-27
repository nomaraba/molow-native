package home

import "math"

// Tile grid constants matching molow frontend/src/lib/ui/most-played-grid.ts.
const (
	TileColWidth = 200.0
	TileColGap   = 8.0
	TileStride   = TileColWidth + TileColGap
)

// ComputeMostPlayedGrid returns the row count (2..4) and column count that fill
// containerWidth without partial clipped columns.
func ComputeMostPlayedGrid(itemCount int, containerWidth float64) (rows, cols int) {
	if itemCount <= 0 {
		return 2, 1
	}
	maxCols := 6
	if containerWidth > 0 {
		maxCols = int(math.Floor((containerWidth + TileColGap) / TileStride))
		if maxCols < 1 {
			maxCols = 1
		}
	}
	if itemCount <= maxCols*2 {
		return 2, int(math.Ceil(float64(itemCount) / 2.0))
	}
	if itemCount <= maxCols*3 {
		return 3, int(math.Ceil(float64(itemCount) / 3.0))
	}
	return 4, maxCols
}
