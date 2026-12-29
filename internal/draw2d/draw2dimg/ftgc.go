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
	painter          *painter
	fillRasterizer   *raster.Rasterizer
	strokeRasterizer *raster.Rasterizer
	width, height    int
	work             *work
}

// NewGraphicContext creates a new Graphic context from an image. The context stops
// drawing after maxWork units of work, a unit is about one nanosecond.
func NewGraphicContext(img *image.RGBA, maxWork int64) *GraphicContext {
	width, height := img.Bounds().Dx(), img.Bounds().Dy()
	w := &work{left: maxWork}
	return &GraphicContext{
		StackGraphicContext: draw2dbase.NewStackGraphicContext(),
		painter:             newPainter(img, w),
		fillRasterizer:      raster.NewRasterizer(width, height),
		strokeRasterizer:    raster.NewRasterizer(width, height),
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

func (gc *GraphicContext) fillBuilder() *FtLineBuilder {
	return newFtLineBuilder(gc.fillRasterizer, gc.width, gc.height, gc.work)
}

func (gc *GraphicContext) strokeBuilder() *FtLineBuilder {
	return newFtLineBuilder(gc.strokeRasterizer, gc.width, gc.height, gc.work)
}

func (gc *GraphicContext) paint(rasterizer *raster.Rasterizer, color color.Color) {
	// a shape that is not complete is not painted
	if !gc.work.done() && !rasterizer.Overflow() {
		gc.painter.SetColor(color)
		rasterizer.Rasterize(gc.painter)
	}
	rasterizer.Clear()
	gc.Current.Path.Clear()
}

// Stroke strokes the paths with the color specified by SetStrokeColor
func (gc *GraphicContext) Stroke(paths ...*draw2d.Path) {
	paths = append(paths, gc.Current.Path)
	gc.strokeRasterizer.UseNonZeroWinding = true

	stroker := draw2dbase.NewLineStroker(gc.Current.Cap, gc.Current.Join, draw2dbase.Transformer{Tr: gc.Current.Tr, Flattener: gc.strokeBuilder()})
	stroker.HalfLineWidth = gc.Current.LineWidth / 2

	var liner draw2dbase.Flattener
	if gc.Current.Dash != nil && len(gc.Current.Dash) > 0 {
		liner = draw2dbase.NewDashConverter(gc.Current.Dash, gc.Current.DashOffset, stroker)
	} else {
		liner = stroker
	}
	for _, p := range paths {
		draw2dbase.Flatten(p, liner, gc.Current.Tr.GetScale())
	}

	gc.paint(gc.strokeRasterizer, gc.Current.StrokeColor)
}

// Fill fills the paths with the color specified by SetFillColor
func (gc *GraphicContext) Fill(paths ...*draw2d.Path) {
	paths = append(paths, gc.Current.Path)
	gc.fillRasterizer.UseNonZeroWinding = gc.Current.FillRule == draw2d.FillRuleWinding

	/**** first method ****/
	flattener := draw2dbase.Transformer{Tr: gc.Current.Tr, Flattener: gc.fillBuilder()}
	for _, p := range paths {
		draw2dbase.Flatten(p, flattener, gc.Current.Tr.GetScale())
	}

	gc.paint(gc.fillRasterizer, gc.Current.FillColor)
}

// FillStroke first fills the paths and than strokes them
func (gc *GraphicContext) FillStroke(paths ...*draw2d.Path) {
	paths = append(paths, gc.Current.Path)
	gc.fillRasterizer.UseNonZeroWinding = gc.Current.FillRule == draw2d.FillRuleWinding
	gc.strokeRasterizer.UseNonZeroWinding = true

	flattener := draw2dbase.Transformer{Tr: gc.Current.Tr, Flattener: gc.fillBuilder()}

	stroker := draw2dbase.NewLineStroker(gc.Current.Cap, gc.Current.Join, draw2dbase.Transformer{Tr: gc.Current.Tr, Flattener: gc.strokeBuilder()})
	stroker.HalfLineWidth = gc.Current.LineWidth / 2

	var liner draw2dbase.Flattener
	if gc.Current.Dash != nil && len(gc.Current.Dash) > 0 {
		liner = draw2dbase.NewDashConverter(gc.Current.Dash, gc.Current.DashOffset, stroker)
	} else {
		liner = stroker
	}

	demux := draw2dbase.DemuxFlattener{Flatteners: []draw2dbase.Flattener{flattener, liner}}
	for _, p := range paths {
		draw2dbase.Flatten(p, demux, gc.Current.Tr.GetScale())
	}

	// Fill
	gc.paint(gc.fillRasterizer, gc.Current.FillColor)
	// Stroke
	gc.paint(gc.strokeRasterizer, gc.Current.StrokeColor)
}
