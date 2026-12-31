// Copyright 2010 The draw2d Authors. All rights reserved.
// created: 13/12/2010 by Laurent Le Goff

package draw2dimg

import (
	"math"
	"sort"

	"github.com/unidoc/emf/internal/raster"
	"golang.org/x/image/math/fixed"
)

const (
	// maxCoord is the largest coordinate passed to the rasterizer unchanged. The
	// rasterizer overflows, and may never return, on lines longer than 1<<18 pixels.
	maxCoord = 1 << 16
	// maxFloat keeps the clipping arithmetic finite.
	maxFloat = 1 << 40
)

// FtLineBuilder passes lines to a rasterizer and clips the lines that leave its range.
type FtLineBuilder struct {
	Adder *raster.Rasterizer
	// clip rectangle: the image with a margin of one pixel
	minX, minY, maxX, maxY float64
	// current point
	x, y float64
	work *work
	// rows of the rasterizer
	minRow, maxRow float64
}

// newFtLineBuilder creates a builder for an image of the given size.
// The adder rasterizes the rows from minRow to maxRow.
func newFtLineBuilder(adder *raster.Rasterizer, width, height, minRow, maxRow int, w *work) *FtLineBuilder {
	return &FtLineBuilder{
		Adder: adder,
		minX:  -1,
		minY:  -1,
		maxX:  float64(width) + 1,
		maxY:  float64(height) + 1,
		work:  w,

		minRow: float64(minRow),
		maxRow: float64(maxRow),
	}
}

func (liner *FtLineBuilder) MoveTo(x, y float64) {
	liner.work.use(lineCost)
	if math.IsNaN(x) || math.IsNaN(y) {
		return
	}
	liner.x, liner.y = clamp(x, -maxFloat, maxFloat), clamp(y, -maxFloat, maxFloat)
	if inRange(liner.x, liner.y) {
		liner.Adder.Start(toFixed(liner.x, liner.y))
	}
}

func (liner *FtLineBuilder) LineTo(x, y float64) {
	liner.work.use(lineCost)
	if liner.work.done() || liner.Adder.Overflow() || math.IsNaN(x) || math.IsNaN(y) {
		return
	}
	x0, y0 := liner.x, liner.y
	x1, y1 := clamp(x, -maxFloat, maxFloat), clamp(y, -maxFloat, maxFloat)
	liner.x, liner.y = x1, y1

	if inRange(x0, y0) && inRange(x1, y1) {
		liner.addLine(x0, y0, x1, y1)
		return
	}

	// Lines above and below the image do not change it. Lines on the left do.
	if (y0 > liner.minY || y1 > liner.minY) && (y0 < liner.maxY || y1 < liner.maxY) {
		liner.addClipped(x0, y0, x1, y1)
	}
	if inRange(x1, y1) {
		liner.Adder.Start(toFixed(x1, y1))
	}
}

// addClipped splits the line where it crosses the sides of the clip rectangle
// and moves the parts outside to the nearest side.
func (liner *FtLineBuilder) addClipped(x0, y0, x1, y1 float64) {
	cuts := make([]float64, 0, 5)
	for _, c := range [4][3]float64{
		{liner.minX, x0, x1}, {liner.maxX, x0, x1},
		{liner.minY, y0, y1}, {liner.maxY, y0, y1},
	} {
		if (c[1] < c[0]) != (c[2] < c[0]) {
			cuts = append(cuts, (c[0]-c[1])/(c[2]-c[1]))
		}
	}
	sort.Float64s(cuts)

	px, py := liner.toClip(x0, y0)
	liner.Adder.Start(toFixed(px, py))
	for _, t := range append(cuts, 1) {
		x, y := liner.toClip(x0+t*(x1-x0), y0+t*(y1-y0))
		liner.addLine(px, py, x, y)
		px, py = x, y
	}
}

func (liner *FtLineBuilder) toClip(x, y float64) (float64, float64) {
	return clamp(x, liner.minX, liner.maxX), clamp(y, liner.minY, liner.maxY)
}

// addLine passes a line to the rasterizer and counts the pixels that it crosses
// in the rows of the rasterizer.
func (liner *FtLineBuilder) addLine(x0, y0, x1, y1 float64) {
	top, bottom := math.Min(y0, y1), math.Max(y0, y1)
	// the rasterizer rounds coordinates between -1 and 0 to row 0
	minRow := liner.minRow - 1
	if bottom < minRow || top > liner.maxRow {
		liner.Adder.Start(toFixed(x1, y1))
		return
	}
	if y0 != y1 {
		height := bottom - top
		rows := math.Max(math.Min(bottom, liner.maxRow)-math.Max(top, minRow), 0)
		width := math.Abs(x1 - x0)
		cells := (width + height) * rows / height
		if liner.minRow == 0 && top <= -1 && bottom > -1 && bottom < 0 {
			// the rasterizer extends the line to y = 0
			cells += width / math.Max(height, 1.0/64)
		}
		liner.work.use(int64(height*rowCost + cells*cellCost))
	}
	if !liner.work.done() {
		liner.Adder.Add1(toFixed(x1, y1))
	}
}

func (liner *FtLineBuilder) LineJoin() {
}

func (liner *FtLineBuilder) Close() {
}

func (liner *FtLineBuilder) End() {
}

func inRange(x, y float64) bool {
	return math.Abs(x) <= maxCoord && math.Abs(y) <= maxCoord
}

func clamp(v, min, max float64) float64 {
	return math.Max(min, math.Min(max, v))
}

func toFixed(x, y float64) fixed.Point26_6 {
	return fixed.Point26_6{X: fixed.Int26_6(x * 64), Y: fixed.Int26_6(y * 64)}
}
