// Copyright 2010 The Freetype-Go Authors. All rights reserved.
// Use of this source code is governed by your choice of either the
// FreeType License or the GNU General Public License version 2 (or
// any later version), both of which can be found in the LICENSE file.

// Package raster provides an anti-aliasing 2-D rasterizer for straight lines.
//
// It is a modified subset of github.com/unidoc/freetype/raster: the cells are kept
// in a slice and sorted by position instead of a linked list per row, which takes
// quadratic time for shapes with many cells in a row.
package raster

import (
	"sort"

	"github.com/unidoc/freetype/raster"
	"golang.org/x/image/math/fixed"
)

const (
	// minCompactCells is the number of cells at which equal cells are first merged.
	minCompactCells = 1 << 16
	// maxCells limits the cells in memory, 24 bytes per cell. It is more than
	// the cells of a few rows of the widest image.
	maxCells = 1 << 22
)

// A cell is the accumulated area/coverage for the pixel at (xi, yi).
type cell struct {
	yi, xi      int32
	area, cover int
}

type cellSorter []cell

func (c cellSorter) Len() int      { return len(c) }
func (c cellSorter) Swap(i, j int) { c[i], c[j] = c[j], c[i] }
func (c cellSorter) Less(i, j int) bool {
	if c[i].yi != c[j].yi {
		return c[i].yi < c[j].yi
	}
	return c[i].xi < c[j].xi
}

// Rasterizer converts lines to spans.
type Rasterizer struct {
	// If false, the default behavior is to use the even-odd winding fill
	// rule during Rasterize.
	UseNonZeroWinding bool

	width, height int
	// The rows to rasterize.
	minRow, maxRow int

	// The current pen position.
	a fixed.Point26_6
	// The current cell and its area/coverage being accumulated.
	xi, yi      int
	area, cover int

	// Saved cells. A pixel can have several cells until they are merged.
	cells []cell
	// Number of cells at which they are merged.
	compactAt int
	overflow  bool
	// Number of cells that have been sorted.
	sortedCells int64

	// Buffers.
	sorted  []cell
	counts  []int
	spanBuf [64]raster.Span
}

// NewRasterizer creates a new Rasterizer with the given bounds.
func NewRasterizer(width, height int) *Rasterizer {
	return &Rasterizer{width: width, height: height, maxRow: height, compactAt: minCompactCells}
}

// SetRows limits the rasterizer to the rows from min to max.
func (r *Rasterizer) SetRows(min, max int) {
	r.minRow, r.maxRow = min, max
}

// Flush saves the current cell. It must be called before the last check of Overflow.
func (r *Rasterizer) Flush() {
	r.saveCell()
}

// Overflow reports whether the shape has too many cells in the rows set by SetRows.
func (r *Rasterizer) Overflow() bool {
	return r.overflow
}

// SortedCells returns the number of cells that have been sorted since the last call.
func (r *Rasterizer) SortedCells() int64 {
	n := r.sortedCells
	r.sortedCells = 0
	return n
}

// saveCell saves any accumulated r.area/r.cover for (r.xi, r.yi).
func (r *Rasterizer) saveCell() {
	if r.area == 0 && r.cover == 0 {
		return
	}
	area, cover := r.area, r.cover
	r.area, r.cover = 0, 0

	if r.yi < r.minRow || r.yi >= r.maxRow || r.overflow {
		return
	}
	xi := r.xi
	if xi < 0 {
		xi = -1
	} else if xi > r.width {
		xi = r.width
	}

	if len(r.cells) >= r.compactAt {
		r.compact()
		if len(r.cells) > maxCells/2 {
			r.overflow = true
			return
		}
		if r.compactAt < 2*len(r.cells) {
			r.compactAt = 2 * len(r.cells)
		}
	}
	r.cells = append(r.cells, cell{int32(r.yi), int32(xi), area, cover})
}

// compact sorts the cells by yi and xi and merges the cells of the same pixel.
func (r *Rasterizer) compact() {
	r.sortedCells += int64(len(r.cells))
	if len(r.cells) < (r.width+r.height)/8 {
		sort.Sort(cellSorter(r.cells))
	} else {
		// radix sort, stable in each pass
		r.countingSort(r.width+2, func(c *cell) int { return int(c.xi) + 1 })
		r.countingSort(r.height, func(c *cell) int { return int(c.yi) })
	}

	n := 0
	for _, c := range r.cells {
		if n > 0 && r.cells[n-1].xi == c.xi && r.cells[n-1].yi == c.yi {
			r.cells[n-1].area += c.area
			r.cells[n-1].cover += c.cover
			continue
		}
		r.cells[n] = c
		n++
	}
	r.cells = r.cells[:n]
}

// countingSort sorts the cells by a key in [0, n).
func (r *Rasterizer) countingSort(n int, key func(c *cell) int) {
	if cap(r.counts) < n+1 {
		r.counts = make([]int, n+1)
	}
	counts := r.counts[:n+1]
	for i := range counts {
		counts[i] = 0
	}
	for i := range r.cells {
		counts[key(&r.cells[i])+1]++
	}
	for i := 1; i < len(counts); i++ {
		counts[i] += counts[i-1]
	}
	if cap(r.sorted) < len(r.cells) {
		r.sorted = make([]cell, len(r.cells), cap(r.cells))
	}
	r.sorted = r.sorted[:len(r.cells)]
	for i := range r.cells {
		k := key(&r.cells[i])
		r.sorted[counts[k]] = r.cells[i]
		counts[k]++
	}
	r.cells, r.sorted = r.sorted, r.cells
}

// setCell sets the (xi, yi) cell that r is accumulating area/coverage for.
func (r *Rasterizer) setCell(xi, yi int) {
	if r.xi != xi || r.yi != yi {
		r.saveCell()
		r.xi, r.yi = xi, yi
	}
}

// scan accumulates area/coverage for the yi'th scanline, going from
// x0 to x1 in the horizontal direction (in 26.6 fixed point co-ordinates)
// and from y0f to y1f fractional vertical units within that scanline.
func (r *Rasterizer) scan(yi int, x0, y0f, x1, y1f fixed.Int26_6) {
	// The cells of the other rows are not saved.
	if yi < r.minRow || yi >= r.maxRow {
		return
	}
	// Break the 26.6 fixed point X co-ordinates into integral and fractional parts.
	x0i := int(x0) / 64
	x0f := x0 - fixed.Int26_6(64*x0i)
	x1i := int(x1) / 64
	x1f := x1 - fixed.Int26_6(64*x1i)

	// A perfectly horizontal scan.
	if y0f == y1f {
		r.setCell(x1i, yi)
		return
	}
	dx, dy := x1-x0, y1f-y0f
	// A single cell scan.
	if x0i == x1i {
		r.area += int((x0f + x1f) * dy)
		r.cover += int(dy)
		return
	}
	// There are at least two cells. Apart from the first and last cells,
	// all intermediate cells go through the full width of the cell,
	// or 64 units in 26.6 fixed point format.
	var (
		p, q, edge0, edge1 fixed.Int26_6
		xiDelta            int
	)
	if dx > 0 {
		p, q = (64-x0f)*dy, dx
		edge0, edge1, xiDelta = 0, 64, 1
	} else {
		p, q = x0f*dy, -dx
		edge0, edge1, xiDelta = 64, 0, -1
	}
	yDelta, yRem := p/q, p%q
	if yRem < 0 {
		yDelta -= 1
		yRem += q
	}
	// Do the first cell.
	xi, y := x0i, y0f
	r.area += int((x0f + edge1) * yDelta)
	r.cover += int(yDelta)
	xi, y = xi+xiDelta, y+yDelta
	r.setCell(xi, yi)
	if xi != x1i {
		// Do all the intermediate cells.
		p = 64 * (y1f - y + yDelta)
		fullDelta, fullRem := p/q, p%q
		if fullRem < 0 {
			fullDelta -= 1
			fullRem += q
		}
		yRem -= q
		for xi != x1i {
			yDelta = fullDelta
			yRem += fullRem
			if yRem >= 0 {
				yDelta += 1
				yRem -= q
			}
			r.area += int(64 * yDelta)
			r.cover += int(yDelta)
			xi, y = xi+xiDelta, y+yDelta
			r.setCell(xi, yi)
		}
	}
	// Do the last cell.
	yDelta = y1f - y
	r.area += int((edge0 + x1f) * yDelta)
	r.cover += int(yDelta)
}

// Start starts a new curve at the given point.
func (r *Rasterizer) Start(a fixed.Point26_6) {
	r.setCell(int(a.X/64), int(a.Y/64))
	r.a = a
}

// Add1 adds a linear segment to the current curve.
func (r *Rasterizer) Add1(b fixed.Point26_6) {
	x0, y0 := r.a.X, r.a.Y
	x1, y1 := b.X, b.Y
	dx, dy := x1-x0, y1-y0
	// Break the 26.6 fixed point Y co-ordinates into integral and fractional
	// parts.
	y0i := int(y0) / 64
	y0f := y0 - fixed.Int26_6(64*y0i)
	y1i := int(y1) / 64
	y1f := y1 - fixed.Int26_6(64*y1i)

	if y0i == y1i {
		// There is only one scanline.
		r.scan(y0i, x0, y0f, x1, y1f)

	} else if dx == 0 {
		// This is a vertical line segment. We avoid calling r.scan and instead
		// manipulate r.area and r.cover directly.
		var (
			edge0, edge1 fixed.Int26_6
			yiDelta      int
		)
		if dy > 0 {
			edge0, edge1, yiDelta = 0, 64, 1
		} else {
			edge0, edge1, yiDelta = 64, 0, -1
		}
		x0i, yi := int(x0)/64, y0i
		x0fTimes2 := (int(x0) - (64 * x0i)) * 2
		// Do the first pixel.
		dcover := int(edge1 - y0f)
		darea := int(x0fTimes2 * dcover)
		r.area += darea
		r.cover += dcover
		yi += yiDelta
		r.setCell(x0i, yi)
		// Do all the intermediate pixels.
		dcover = int(edge1 - edge0)
		darea = int(x0fTimes2 * dcover)
		for yi != y1i {
			r.area += darea
			r.cover += dcover
			yi += yiDelta
			r.setCell(x0i, yi)
		}
		// Do the last pixel.
		dcover = int(y1f - edge0)
		darea = int(x0fTimes2 * dcover)
		r.area += darea
		r.cover += dcover

	} else {
		// There are at least two scanlines. Apart from the first and last
		// scanlines, all intermediate scanlines go through the full height of
		// the row, or 64 units in 26.6 fixed point format.
		var (
			p, q, edge0, edge1 fixed.Int26_6
			yiDelta            int
		)
		if dy > 0 {
			p, q = (64-y0f)*dx, dy
			edge0, edge1, yiDelta = 0, 64, 1
		} else {
			p, q = y0f*dx, -dy
			edge0, edge1, yiDelta = 64, 0, -1
		}
		xDelta, xRem := p/q, p%q
		if xRem < 0 {
			xDelta -= 1
			xRem += q
		}
		// Do the first scanline.
		x, yi := x0, y0i
		r.scan(yi, x, y0f, x+xDelta, edge1)
		x, yi = x+xDelta, yi+yiDelta
		r.setCell(int(x)/64, yi)
		if yi != y1i {
			// Do all the intermediate scanlines.
			p = 64 * dx
			fullDelta, fullRem := p/q, p%q
			if fullRem < 0 {
				fullDelta -= 1
				fullRem += q
			}
			xRem -= q
			for yi != y1i {
				xDelta = fullDelta
				xRem += fullRem
				if xRem >= 0 {
					xDelta += 1
					xRem -= q
				}
				r.scan(yi, x, edge0, x+xDelta, edge1)
				x, yi = x+xDelta, yi+yiDelta
				r.setCell(int(x)/64, yi)
			}
		}
		// Do the last scanline.
		r.scan(yi, x, edge0, x1, y1f)
	}
	// The next lineTo starts from b.
	r.a = b
}

// areaToAlpha converts an area value to a uint32 alpha value. A completely
// filled pixel corresponds to an area of 64*64*2, and an alpha of 0xffff. The
// conversion of area values greater than this depends on the winding rule:
// even-odd or non-zero.
func (r *Rasterizer) areaToAlpha(area int) uint32 {
	// The C Freetype implementation (version 2.3.12) does "alpha := area>>1"
	// without the +1. Round-to-nearest gives a more symmetric result than
	// round-down. The C implementation also returns 8-bit alpha, not 16-bit
	// alpha.
	a := (area + 1) >> 1
	if a < 0 {
		a = -a
	}
	alpha := uint32(a)
	if r.UseNonZeroWinding {
		if alpha > 0x0fff {
			alpha = 0x0fff
		}
	} else {
		alpha &= 0x1fff
		if alpha > 0x1000 {
			alpha = 0x2000 - alpha
		} else if alpha == 0x1000 {
			alpha = 0x0fff
		}
	}
	// alpha is now in the range [0x0000, 0x0fff]. Convert that 12-bit alpha to
	// 16-bit alpha.
	return alpha<<4 | alpha>>8
}

// Rasterize converts r's accumulated curves into Spans for p. The Spans passed
// to p are non-overlapping, and sorted by Y and then X. They all have non-zero
// width (and 0 <= X0 < X1 <= r.width) and non-zero A, except for the final
// Span, which has Y, X0, X1 and A all equal to zero.
func (r *Rasterizer) Rasterize(p raster.Painter) {
	r.saveCell()
	r.compact()
	s := 0
	for c := 0; c < len(r.cells); {
		yi := int(r.cells[c].yi)
		xi, cover := 0, 0
		for ; c < len(r.cells) && int(r.cells[c].yi) == yi; c++ {
			if cover != 0 && int(r.cells[c].xi) > xi {
				alpha := r.areaToAlpha(cover * 64 * 2)
				if alpha != 0 {
					xi0, xi1 := xi, int(r.cells[c].xi)
					if xi0 < 0 {
						xi0 = 0
					}
					if xi1 >= r.width {
						xi1 = r.width
					}
					if xi0 < xi1 {
						r.spanBuf[s] = raster.Span{Y: yi, X0: xi0, X1: xi1, Alpha: alpha}
						s++
					}
				}
			}
			cover += r.cells[c].cover
			alpha := r.areaToAlpha(cover*64*2 - r.cells[c].area)
			xi = int(r.cells[c].xi) + 1
			if alpha != 0 {
				xi0, xi1 := int(r.cells[c].xi), xi
				if xi0 < 0 {
					xi0 = 0
				}
				if xi1 >= r.width {
					xi1 = r.width
				}
				if xi0 < xi1 {
					r.spanBuf[s] = raster.Span{Y: yi, X0: xi0, X1: xi1, Alpha: alpha}
					s++
				}
			}
			if s > len(r.spanBuf)-2 {
				p.Paint(r.spanBuf[:s], false)
				s = 0
			}
		}
	}
	p.Paint(r.spanBuf[:s], true)
}

// Clear cancels any previous calls to r.Start or r.Add1.
func (r *Rasterizer) Clear() {
	r.a = fixed.Point26_6{}
	r.xi = 0
	r.yi = 0
	r.area = 0
	r.cover = 0
	r.cells = r.cells[:0]
	r.compactAt = minCompactCells
	r.overflow = false
}
