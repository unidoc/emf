// Copyright 2010 The draw2d Authors. All rights reserved.
// created: 21/11/2010 by Laurent Le Goff

package draw2dimg

import (
	"image"
	"image/color"

	"github.com/unidoc/emf/internal/draw2d"
	"github.com/unidoc/emf/internal/draw2d/draw2dbase"

	"github.com/unidoc/emf/internal/raster"
)

// GraphicContext is the implementation of draw2d.GraphicContext for a raster image
type GraphicContext struct {
	*draw2dbase.StackGraphicContext
	painter       *painter
	rasterizer    *raster.Rasterizer
	width, height int
	work          *work
}

// NewGraphicContext creates a new Graphic context from an image. The context stops
// drawing after maxWork units of work, a unit is about one nanosecond.
func NewGraphicContext(img *image.RGBA, maxWork int64) *GraphicContext {
	width, height := img.Bounds().Dx(), img.Bounds().Dy()
	w := &work{left: maxWork}
	return &GraphicContext{
		StackGraphicContext: draw2dbase.NewStackGraphicContext(),
		painter:             newPainter(img, w),
		rasterizer:          raster.NewRasterizer(width, height),
		width:               width,
		height:              height,
		work:                w,
	}
}

// UseWork adds n units to the work done by the context.
func (gc *GraphicContext) UseWork(n int64) {
	gc.work.use(n)
}

// WorkDone reports whether the context has stopped drawing.
func (gc *GraphicContext) WorkDone() bool {
	return gc.work.done()
}

// paint paints the shape that trace passes to a flattener. It draws a shape
// with too many cells in parts, which bounds the memory.
func (gc *GraphicContext) paint(color color.Color, trace func(draw2dbase.Flattener)) {
	gc.painter.SetColor(color)
	if gc.painter.transparent {
		return
	}
	gc.paintRows(0, gc.height, trace)
	gc.rasterizer.SetRows(0, gc.height)
}

func (gc *GraphicContext) paintRows(min, max int, trace func(draw2dbase.Flattener)) {
	gc.rasterizer.SetRows(min, max)
	trace(draw2dbase.Transformer{
		Tr:        gc.Current.Tr,
		Flattener: newFtLineBuilder(gc.rasterizer, gc.width, gc.height, min, max, gc.work),
	})

	gc.rasterizer.Flush()
	overflow := gc.rasterizer.Overflow()
	// a shape that is not complete is not painted
	if !gc.work.done() && !overflow {
		gc.rasterizer.Rasterize(gc.painter)
	}
	gc.rasterizer.Clear()
	gc.work.use(gc.rasterizer.SortedCells() * sortedCellCost)

	if overflow && !gc.work.done() && max-min > 1 {
		middle := (min + max) / 2
		gc.paintRows(min, middle, trace)
		gc.paintRows(middle, max, trace)
	}
}

func (gc *GraphicContext) fill(paths []*draw2d.Path) {
	gc.rasterizer.UseNonZeroWinding = gc.Current.FillRule == draw2d.FillRuleWinding
	gc.paint(gc.Current.FillColor, func(flattener draw2dbase.Flattener) {
		for _, p := range paths {
			draw2dbase.Flatten(p, flattener, gc.Current.Tr.GetScale())
		}
	})
}

func (gc *GraphicContext) stroke(paths []*draw2d.Path) {
	gc.rasterizer.UseNonZeroWinding = true
	gc.paint(gc.Current.StrokeColor, func(flattener draw2dbase.Flattener) {
		stroker := draw2dbase.NewLineStroker(gc.Current.Cap, gc.Current.Join, flattener)
		stroker.HalfLineWidth = gc.Current.LineWidth / 2

		var liner draw2dbase.Flattener = stroker
		if len(gc.Current.Dash) > 0 {
			liner = draw2dbase.NewDashConverter(gc.Current.Dash, gc.Current.DashOffset, stroker)
		}
		for _, p := range paths {
			draw2dbase.Flatten(p, liner, gc.Current.Tr.GetScale())
		}
	})
}

// Stroke strokes the paths with the color specified by SetStrokeColor
func (gc *GraphicContext) Stroke(paths ...*draw2d.Path) {
	gc.stroke(append(paths, gc.Current.Path))
	gc.Current.Path.Clear()
}

// Fill fills the paths with the color specified by SetFillColor
func (gc *GraphicContext) Fill(paths ...*draw2d.Path) {
	gc.fill(append(paths, gc.Current.Path))
	gc.Current.Path.Clear()
}

// FillStroke first fills the paths and than strokes them
func (gc *GraphicContext) FillStroke(paths ...*draw2d.Path) {
	paths = append(paths, gc.Current.Path)
	gc.fill(paths)
	gc.stroke(paths)
	gc.Current.Path.Clear()
}
