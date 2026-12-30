// Copyright 2015 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package downscale reduces images with the Catmull-Rom kernel.
//
// It is a modified subset of golang.org/x/image/draw. The result is the same, but
// the rows of the source image are processed one by one, so the memory does not
// depend on the height of the source image.
package downscale

import (
	"image"
	"math"
)

// support is the support of the Catmull-Rom kernel.
const support = 2

func catmullRom(t float64) float64 {
	if t < 1 {
		return (1.5*t-2.5)*t*t + 1
	}
	return ((-0.5*t+2.5)*t-4)*t + 2
}

// contrib is the weight of a source column or row.
type contrib struct {
	coord  int
	weight float64
}

// distrib holds the contributions to a destination column or row.
type distrib struct {
	contribs       []contrib
	invTotalWeight float64
}

// newDistribs distributes sw source columns (or rows) over the destination
// columns (or rows) from min to max of dw.
func newDistribs(dw, sw, min, max int) []distrib {
	scale := float64(sw) / float64(dw)
	halfWidth, kernelArgScale := float64(support), 1.0
	// When shrinking, broaden the effective kernel support so that we still
	// visit every source pixel.
	if scale > 1 {
		halfWidth *= scale
		kernelArgScale = 1 / scale
	}

	distribs := make([]distrib, max-min)
	for k := range distribs {
		center := (float64(min+k)+0.5)*scale - 0.5
		first := int(math.Max(math.Floor(center-halfWidth), 0))
		last := int(math.Min(math.Ceil(center+halfWidth), float64(sw)))

		d := &distribs[k]
		totalWeight := 0.0
		for coord := first; coord < last; coord++ {
			t := math.Abs((center - float64(coord)) * kernelArgScale)
			if t >= support {
				continue
			}
			weight := catmullRom(t)
			if weight == 0 {
				continue
			}
			totalWeight += weight
			d.contribs = append(d.contribs, contrib{coord, weight})
		}
		d.invTotalWeight = 1 / totalWeight
	}
	return distribs
}

// Image scales src, an *image.RGBA or *image.Gray, to dw x dh pixels, which must not be
// larger than src. It returns the part of the result inside visible.
func Image(src image.Image, dw, dh int, visible image.Rectangle) *image.RGBA {
	visible = visible.Intersect(image.Rect(0, 0, dw, dh))
	dst := image.NewRGBA(visible)
	if visible.Empty() {
		return dst
	}

	size := src.Bounds().Size()
	columns := newDistribs(dw, size.X, visible.Min.X, visible.Max.X)
	rows := newDistribs(dh, size.Y, visible.Min.Y, visible.Max.Y)

	// line is a scaled source row, sums are the destination rows in progress
	line := make([][4]float64, len(columns))
	sums := make([][][4]float64, len(rows))
	var free [][][4]float64

	first := 0
	for y := 0; y < size.Y && first < len(rows); y++ {
		scaled := false
		for i := first; i < len(rows); i++ {
			row := &rows[i]
			if len(row.contribs) == 0 {
				continue
			}
			if row.contribs[0].coord > y {
				if sums[i] == nil {
					break
				}
				// source rows with zero weight are not in contribs
				continue
			}
			if !scaled {
				scaleLine(line, src, y, columns)
				scaled = true
			}
			if sums[i] == nil {
				if n := len(free); n > 0 {
					sums[i], free = free[n-1], free[:n-1]
				} else {
					sums[i] = make([][4]float64, len(columns))
				}
			}

			weight := row.contribs[0].weight
			for x, p := range line {
				sum := &sums[i][x]
				sum[0] += p[0] * weight
				sum[1] += p[1] * weight
				sum[2] += p[2] * weight
				sum[3] += p[3] * weight
			}

			row.contribs = row.contribs[1:]
			if len(row.contribs) == 0 {
				storeRow(dst.Pix[i*dst.Stride:], sums[i], row.invTotalWeight)
				for x := range sums[i] {
					sums[i][x] = [4]float64{}
				}
				free = append(free, sums[i])
				sums[i] = nil
			}
		}
		for first < len(rows) && len(rows[first].contribs) == 0 {
			first++
		}
	}
	return dst
}

// scaleLine scales row y of src horizontally.
func scaleLine(line [][4]float64, src image.Image, y int, columns []distrib) {
	switch src := src.(type) {
	case *image.Gray:
		pix := src.Pix[y*src.Stride:]
		for x := range columns {
			var v float64
			for _, c := range columns[x].contribs {
				v += float64(uint32(pix[c.coord])*0x101) * c.weight
			}
			v *= columns[x].invTotalWeight / 0xffff
			line[x] = [4]float64{v, v, v, 1}
		}
	case *image.RGBA:
		pix := src.Pix[y*src.Stride:]
		for x := range columns {
			var r, g, b, a float64
			for _, c := range columns[x].contribs {
				p := pix[c.coord*4 : c.coord*4+4]
				r += float64(uint32(p[0])*0x101) * c.weight
				g += float64(uint32(p[1])*0x101) * c.weight
				b += float64(uint32(p[2])*0x101) * c.weight
				a += float64(uint32(p[3])*0x101) * c.weight
			}
			inv := columns[x].invTotalWeight / 0xffff
			line[x] = [4]float64{r * inv, g * inv, b * inv, a * inv}
		}
	}
}

// storeRow writes a destination row to pix.
func storeRow(pix []uint8, sums [][4]float64, invTotalWeight float64) {
	for x, sum := range sums {
		for i, v := range sum {
			if v > sum[3] {
				v = sum[3]
			}
			pix[x*4+i] = toUint8(v * invTotalWeight)
		}
	}
}

// toUint8 converts the range [0.0, 1.0] to [0, 0xff].
func toUint8(f float64) uint8 {
	i := int32(0xffff*f + 0.5)
	if i > 0xffff {
		return 0xff
	}
	if i > 0 {
		return uint8(i >> 8)
	}
	return 0
}
