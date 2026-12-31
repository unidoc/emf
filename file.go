package emf

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"os"

	"github.com/unidoc/emf/internal/draw2d/draw2dimg"
)

type EmfFile struct {
	Header  *HeaderRecord
	Records []Recorder
	EOF     *EOFRecord
}

var errNoHeader = errors.New("first record is not a header")

// ReadFile parses an EMF file. It returns an error if the file is malformed
// or if its image is larger than 65536 pixels on a side or 128 Mi pixels in total.
func ReadFile(data []byte) (*EmfFile, error) {
	reader := bytes.NewReader(data)
	file := &EmfFile{}

	for reader.Len() > 0 {
		rec, err := readRecord(reader)

		if err != nil {
			return nil, err
		}

		if _, ok := rec.(*HeaderRecord); !ok && file.Header == nil {
			return nil, errNoHeader
		}

		switch rec := rec.(type) {
		case *HeaderRecord:
			if file.Header != nil {
				return nil, errors.New("header is not the first record")
			}
			if err := checkImageSize(rec.imageSize()); err != nil {
				return nil, err
			}
			file.Header = rec
		case *EOFRecord:
			file.EOF = rec
		default:
			file.Records = append(file.Records, rec)
		}
	}

	if file.Header == nil {
		return nil, errNoHeader
	}

	return file, nil
}

type context struct {
	draw2dimg.GraphicContext
	img     draw.Image
	objects map[uint32]interface{}

	w, h int

	wo, vo *PointL
	we, ve *SizeL
	mm     uint32

	// path elements held by saved states, in total and per state
	savedPath  int
	savedSizes []int
	// EMR_SAVEDC records ignored because of maxSavedPath
	skippedSaves int
}

func (f *EmfFile) initContext(w, h int, maxWork int64) *context {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	gc := draw2dimg.NewGraphicContext(img, maxWork)

	return &context{
		GraphicContext: *gc,
		img:            img,
		w:              w,
		h:              h,
		mm:             MM_TEXT,
		objects:        make(map[uint32]interface{}),
	}
}

func (ctx context) applyTransformation() {
	if ctx.we == nil || ctx.ve == nil {
		return
	}

	switch ctx.mm {
	case MM_ISOTROPIC, MM_ANISOTROPIC:
		sx := float64(ctx.ve.Cx) / float64(ctx.we.Cx)
		sy := float64(ctx.ve.Cy) / float64(ctx.we.Cy)
		ctx.Scale(sx, sy)
	default:
		sx := float64(ctx.w) / float64(ctx.we.Cx)
		sy := float64(ctx.h) / float64(ctx.we.Cy)
		ctx.Scale(sx, sy)

	}
}

// Draw renders the file. Records with invalid data are skipped. The image is
// incomplete if the file needs an extreme amount of drawing work.
func (f *EmfFile) Draw() image.Image {
	if f.Header == nil || checkImageSize(f.Header.imageSize()) != nil {
		return image.NewRGBA(image.Rectangle{})
	}
	return f.drawContext(maxDrawWork).img
}

// drawContext draws the records on a new context until maxWork is used.
func (f *EmfFile) drawContext(maxWork int64) *context {
	width, height := f.Header.imageSize()

	bounds := f.Header.Bounds
	ctx := f.initContext(int(width), int(height), maxWork)

	if bounds.Left != 0 || bounds.Top != 0 {
		ctx.Translate(-float64(bounds.Left), -float64(bounds.Top))
	}

	for _, rec := range f.Records {
		if ctx.WorkDone() {
			fmt.Fprintln(os.Stderr, "emf: too much drawing work, the image is incomplete")
			break
		}
		rec.Draw(ctx)
	}

	return ctx
}
