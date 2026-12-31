package draw2dimg

import (
	"image"
	"image/color"

	"github.com/unidoc/freetype/raster"
)

// Costs of the drawing operations, in units of about one nanosecond.
const (
	lineCost         = 50
	rowCost          = 4
	cellCost         = 20
	sortedCellCost   = 40
	blendedPixelCost = 16
)

// work is the drawing work that is left.
type work struct {
	left int64
}

func (w *work) use(n int64) {
	if n >= w.left {
		w.left = 0
		return
	}
	w.left -= n
}

func (w *work) done() bool {
	return w.left <= 0
}

// painter paints spans and counts the painted pixels.
type painter struct {
	*raster.RGBAPainter
	work        *work
	pix         [4]uint8
	opaque      bool
	transparent bool
}

func newPainter(img *image.RGBA, w *work) *painter {
	return &painter{RGBAPainter: raster.NewRGBAPainter(img), work: w}
}

// SetColor sets the color of the next spans.
func (p *painter) SetColor(c color.Color) {
	p.RGBAPainter.SetColor(c)
	r, g, b, a := c.RGBA()
	p.pix = [4]uint8{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), uint8(a >> 8)}
	p.opaque = a == 0xffff
	p.transparent = a == 0
}

// Paint implements raster.Painter. Spans that hide the image are filled directly,
// other spans are blended by RGBAPainter.
func (p *painter) Paint(ss []raster.Span, done bool) {
	if p.transparent {
		return
	}
	for i, s := range ss {
		width := int64(s.X1 - s.X0)
		if !p.opaque || s.Alpha != 0xffff || !image.Rect(s.X0, s.Y, s.X1, s.Y+1).In(p.Image.Rect) {
			p.work.use(width * blendedPixelCost)
			p.RGBAPainter.Paint(ss[i:i+1], false)
			continue
		}
		p.work.use(width)
		row := p.Image.Pix[p.Image.PixOffset(s.X0, s.Y):p.Image.PixOffset(s.X1, s.Y)]
		for n := copy(row, p.pix[:]); n < len(row); n *= 2 {
			copy(row[n:], row[:n])
		}
	}
}
