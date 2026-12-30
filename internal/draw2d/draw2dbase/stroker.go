// Copyright 2010 The draw2d Authors. All rights reserved.
// created: 13/12/2010 by Laurent Le Goff

package draw2dbase

import (
	"math"

	"github.com/unidoc/emf/internal/draw2d"
)

type LineStroker struct {
	Flattener     Flattener
	HalfLineWidth float64
	Cap           draw2d.LineCap
	Join          draw2d.LineJoin
	// points of the current line, two values per point
	points []float64
	// lengths of points at which the line was closed
	closes []int
	x, y   float64
}

func NewLineStroker(c draw2d.LineCap, j draw2d.LineJoin, flattener Flattener) *LineStroker {
	l := new(LineStroker)
	l.Flattener = flattener
	l.HalfLineWidth = 0.5
	l.Cap = c
	l.Join = j
	return l
}

func (l *LineStroker) MoveTo(x, y float64) {
	l.x, l.y = x, y
}

func (l *LineStroker) LineTo(x, y float64) {
	l.line(l.x, l.y, x, y)
}

func (l *LineStroker) LineJoin() {

}

func (l *LineStroker) line(x1, y1, x2, y2 float64) {
	if vectorDistance(x2-x1, y2-y1) != 0 {
		if len(l.points) == 0 {
			l.points = append(l.points, x1, y1)
		}
		l.points = append(l.points, x2, y2)
		l.x, l.y = x2, y2
	}
}

func (l *LineStroker) Close() {
	if len(l.points) > 0 {
		l.closes = append(l.closes, len(l.points))
	}
}

// offset returns the vector from the line to its outline for the segment that ends at points[i].
func (l *LineStroker) offset(i int) (nx, ny float64) {
	dx := l.points[i] - l.points[i-2]
	dy := l.points[i+1] - l.points[i-1]
	d := vectorDistance(dx, dy)
	return dy * l.HalfLineWidth / d, -(dx * l.HalfLineWidth / d)
}

// End passes the outline of the line to the flattener: one side forward, then the other side back.
func (l *LineStroker) End() {
	if p := l.points; len(p) > 0 {
		nx, ny := l.offset(2)
		startX, startY := p[0]+nx, p[1]+ny
		backX, backY := p[0]-nx, p[1]-ny

		l.Flattener.MoveTo(startX, startY)
		c := 0
		for i := 2; i < len(p); i += 2 {
			nx, ny := l.offset(i)
			if i > 2 {
				l.Flattener.LineTo(p[i-2]+nx, p[i-1]+ny)
			}
			l.Flattener.LineTo(p[i]+nx, p[i+1]+ny)
			for ; c < len(l.closes) && l.closes[c] == i+2; c++ {
				l.Flattener.LineTo(startX, startY)
			}
		}
		for i := len(p) - 2; i > 0; i -= 2 {
			for ; c > 0 && l.closes[c-1] == i+2; c-- {
				l.Flattener.LineTo(backX, backY)
			}
			nx, ny := l.offset(i)
			l.Flattener.LineTo(p[i]-nx, p[i+1]-ny)
			l.Flattener.LineTo(p[i-2]-nx, p[i-1]-ny)
		}
		l.Flattener.LineTo(startX, startY)
	}
	l.Flattener.End()
	// reinit points
	l.points = l.points[0:0]
	l.closes = l.closes[0:0]
	l.x, l.y = 0, 0
}

func vectorDistance(dx, dy float64) float64 {
	return float64(math.Sqrt(dx*dx + dy*dy))
}
