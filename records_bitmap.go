package emf

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/draw"
	"io"
	"os"

	"github.com/unidoc/emf/internal/downscale"
)

type bitmapRecord struct {
	Record
	Bounds                       RectL
	xDest, yDest, cxDest, cyDest int32
	BitBltRasterOperation        uint32
	xSrc, ySrc                   int32
	XformSrc                     XForm
	BkColorSrc                   ColorRef
	UsageSrc                     uint32
	offBmiSrc, cbBmiSrc          uint32
	offBitsSrc, cbBitsSrc        uint32
	// only for EMR_STRETCHBLT
	cxSrc, cySrc int32

	BmiSrc  BitmapInfoHeader
	BitsSrc []byte
}

// unified reader function for EMR_BITBLT and EMR_STRETCHBLT
func (r *bitmapRecord) read(reader *bytes.Reader) (Recorder, error) {
	if err := binary.Read(reader, binary.LittleEndian, &r.Bounds); err != nil {
		return nil, err
	}

	if err := binary.Read(reader, binary.LittleEndian, &r.xDest); err != nil {
		return nil, err
	}

	if err := binary.Read(reader, binary.LittleEndian, &r.yDest); err != nil {
		return nil, err
	}

	if err := binary.Read(reader, binary.LittleEndian, &r.cxDest); err != nil {
		return nil, err
	}

	if err := binary.Read(reader, binary.LittleEndian, &r.cyDest); err != nil {
		return nil, err
	}

	if err := binary.Read(reader, binary.LittleEndian, &r.BitBltRasterOperation); err != nil {
		return nil, err
	}

	if err := binary.Read(reader, binary.LittleEndian, &r.xSrc); err != nil {
		return nil, err
	}

	if err := binary.Read(reader, binary.LittleEndian, &r.ySrc); err != nil {
		return nil, err
	}

	if err := binary.Read(reader, binary.LittleEndian, &r.XformSrc); err != nil {
		return nil, err
	}

	if err := binary.Read(reader, binary.LittleEndian, &r.BkColorSrc); err != nil {
		return nil, err
	}

	if err := binary.Read(reader, binary.LittleEndian, &r.UsageSrc); err != nil {
		return nil, err
	}

	if err := binary.Read(reader, binary.LittleEndian, &r.offBmiSrc); err != nil {
		return nil, err
	}

	if err := binary.Read(reader, binary.LittleEndian, &r.cbBmiSrc); err != nil {
		return nil, err
	}

	if err := binary.Read(reader, binary.LittleEndian, &r.offBitsSrc); err != nil {
		return nil, err
	}

	if err := binary.Read(reader, binary.LittleEndian, &r.cbBitsSrc); err != nil {
		return nil, err
	}

	if r.Type == EMR_STRETCHBLT {
		if err := binary.Read(reader, binary.LittleEndian, &r.cxSrc); err != nil {
			return nil, err
		}

		if err := binary.Read(reader, binary.LittleEndian, &r.cySrc); err != nil {
			return nil, err
		}
	}

	// size of the fields before the bitmap
	var rsize uint32
	if r.Type == EMR_STRETCHBLT {
		rsize = 108
	} else if r.Type == EMR_BITBLT {
		rsize = 100
	}

	if err := r.readBitmap(reader, rsize); err != nil {
		return nil, err
	}

	return r, nil
}

// readBitmap reads the bitmap that follows the first rsize bytes of the record.
func (r *bitmapRecord) readBitmap(reader *bytes.Reader, rsize uint32) error {
	// no bitmap data
	if r.offBmiSrc == 0 || r.cbBmiSrc == 0 || r.cbBitsSrc == 0 {
		return nil
	}

	// BitmapBuffer
	// skipping UndefinedSpace1
	if r.offBmiSrc < rsize {
		return fmt.Errorf("invalid bitmap header offset %d", r.offBmiSrc)
	}
	if err := seekRecord(reader, int64(r.offBmiSrc)); err != nil {
		return err
	}
	if err := binary.Read(reader, binary.LittleEndian, &r.BmiSrc); err != nil {
		return err
	}

	// skipping UndefinedSpace2
	space := int64(r.offBitsSrc) - int64(r.offBmiSrc) - int64(r.BmiSrc.HeaderSize)
	if space < 0 || space > int64(reader.Len()) {
		return fmt.Errorf("invalid bitmap data offset %d", r.offBitsSrc)
	}
	if _, err := reader.Seek(space, io.SeekCurrent); err != nil {
		return err
	}

	var err error
	r.BitsSrc, err = readBits(reader, r.cbBitsSrc)
	return err
}

// validSize reports whether the bitmap has valid dimensions and enough data for them.
func (r *bitmapRecord) validSize() bool {
	width, height := int64(r.BmiSrc.Width), int64(r.BmiSrc.Height)
	if width <= 0 || height == 0 || checkImageSize(width, height) != nil {
		return false
	}
	// height is negative for top-down bitmaps
	if height < 0 {
		height = -height
	}

	bits := width * int64(r.BmiSrc.BitCount)
	line := (bits + 31) / 32 * 4
	last := line
	if r.BmiSrc.BitCount == BI_BITCOUNT_1 {
		// the padding of the last line is not used
		last = (bits + 7) / 8
	}
	return line*(height-1)+last <= int64(len(r.BitsSrc))
}

// bytesPerPixel holds the supported bit counts.
var bytesPerPixel = map[uint16]int{
	BI_BITCOUNT_1: 0,
	BI_BITCOUNT_3: 1,
	BI_BITCOUNT_5: 3,
	BI_BITCOUNT_4: 2,
	BI_BITCOUNT_6: 4,
}

func (r *bitmapRecord) readImage() image.Image {
	bpp, ok := bytesPerPixel[r.BmiSrc.BitCount]

	if !ok {
		fmt.Fprintln(os.Stderr, "emf: unsupported bitmap type", r.BmiSrc.BitCount)
		return nil
	}

	if !r.validSize() {
		fmt.Fprintln(os.Stderr, "emf: invalid bitmap size", r.BmiSrc.Width, r.BmiSrc.Height)
		return nil
	}

	// src image width and height
	width, height := int(r.BmiSrc.Width), int(r.BmiSrc.Height)
	// bytes per line with padding to 4 bytes
	bpl := ((width*int(r.BmiSrc.BitCount) + 31) & 0xFFFFFFE0) / 8

	switch r.BmiSrc.BitCount {
	case BI_BITCOUNT_1:
		img := image.NewRGBA(image.Rect(0, 0, width, height))
		// we don't read it
		colors := map[int][]byte{0: {0, 0, 0, 0}, 1: {255, 255, 255, 0}}

		mask := []byte{0x80, 0x40, 0x20, 0x10, 0x08, 0x04, 0x02, 0x01}

		for y := 0; y < height; y++ {
			for x := 0; x < width; x++ {
				p := img.PixOffset(x, height-y-1)
				c := colors[0]
				if (r.BitsSrc[y*bpl+x/8] & mask[x%8]) > 0 {
					c = colors[1]
				}
				img.Pix[p+0] = c[2]
				img.Pix[p+1] = c[1]
				img.Pix[p+2] = c[0]
				img.Pix[p+3] = 0xff
			}
		}
		return img

	case BI_BITCOUNT_3:
		img := image.NewGray(image.Rect(0, 0, width, height))
		ix := 0
		// BMP images are stored bottom-up
		for y := height - 1; y >= 0; y-- {
			b := r.BitsSrc[y*bpl : y*bpl+bpl]
			p := img.Pix[ix*img.Stride : ix*img.Stride+img.Stride]
			for i, j := 0, 0; i < len(p); i, j = i+1, j+bpp {
				p[i] = b[j]
			}
			ix = ix + 1
		}
		return img

	case BI_BITCOUNT_4:
		if r.BmiSrc.Compression != BI_RGB {
			fmt.Fprintln(os.Stderr, "emf: unsupported compression type", r.BmiSrc.Compression)
			return nil
		}

		img := image.NewRGBA(image.Rect(0, 0, width, height))
		ix := 0
		// BMP images are stored bottom-up
		for y := height - 1; y >= 0; y-- {
			b := r.BitsSrc[y*bpl : y*bpl+bpl]
			p := img.Pix[ix*img.Stride : ix*img.Stride+img.Stride]
			for i, j := 0, 0; i < len(p); i, j = i+4, j+bpp {
				// The relative intensities of red, green, and blue
				// are represented with 5 bits for each color component.
				c := uint16(b[j+1])<<8 | uint16(b[j])
				p[i+0] = uint8((c>>10)&0x001f) * 8
				p[i+1] = uint8((c>>5)&0x001f) * 8
				p[i+2] = uint8(c&0x001f) * 8
				p[i+3] = 0xff
			}
			ix = ix + 1
		}
		return img

	case BI_BITCOUNT_5, BI_BITCOUNT_6:
		img := image.NewRGBA(image.Rect(0, 0, width, height))
		ix := 0
		// BMP images are stored bottom-up
		for y := height - 1; y >= 0; y-- {
			b := r.BitsSrc[y*bpl : y*bpl+bpl]
			p := img.Pix[ix*img.Stride : ix*img.Stride+img.Stride]
			for i, j := 0, 0; i < len(p); i, j = i+4, j+bpp {
				// color in BMP stored in BGR order
				p[i+0] = b[j+2]
				p[i+1] = b[j+1]
				p[i+2] = b[j+0]
				p[i+3] = 0xff
			}
			ix = ix + 1
		}
		return img
	}
	return nil
}

// sourcePixels returns the number of pixels to decode, 0 if the bitmap is not drawn.
func (r *bitmapRecord) sourcePixels() int64 {
	if _, ok := bytesPerPixel[r.BmiSrc.BitCount]; !ok || !r.validSize() {
		return 0
	}
	if r.BmiSrc.BitCount == BI_BITCOUNT_4 && r.BmiSrc.Compression != BI_RGB {
		return 0
	}
	pixels := int64(r.BmiSrc.Width) * int64(r.BmiSrc.Height)
	if pixels < 0 {
		return -pixels
	}
	return pixels
}

func (r *bitmapRecord) Draw(ctx *context) {
	// dest image rectangle
	tx, ty := ctx.GetMatrixTransform().GetTranslation()
	if !validTranslation(tx) || !validTranslation(ty) {
		return
	}
	rect := image.Rect(
		destCoord(r.Bounds.Left, tx), destCoord(r.Bounds.Top, ty),
		destCoord(r.Bounds.Right, tx), destCoord(r.Bounds.Bottom, ty))
	visible := rect.Intersect(ctx.img.Bounds())
	if visible.Empty() {
		return
	}

	ctx.UseWork(r.sourcePixels() * decodePixelCost)
	if ctx.WorkDone() {
		return
	}
	img := r.readImage()
	if img == nil {
		return
	}

	// Record bounds often differs for 1px with image size.
	// Call scaling only if image size is bigger than record bounds because
	// this procedure is very expensive.
	if img.Bounds().Dx() > rect.Dx()+1 && img.Bounds().Dy() > rect.Dy()+1 {
		ctx.UseWork(r.sourcePixels() * scalePixelCost)
		if ctx.WorkDone() {
			return
		}
		scaled := downscale.Image(img, rect.Dx(), rect.Dy(), visible.Sub(rect.Min))
		draw.Draw(ctx.img, visible, scaled, scaled.Rect.Min, draw.Over)
		return
	}

	draw.Draw(ctx.img, rect, img, image.Point{}, draw.Over)
}

type BitbltRecord struct {
	bitmapRecord
}

func readBitbltRecord(reader *bytes.Reader, size uint32) (Recorder, error) {
	r := &BitbltRecord{}
	r.Record = Record{Type: EMR_BITBLT, Size: size}
	return r.read(reader)
}

type StretchbltRecord struct {
	bitmapRecord
}

func readStretchbltRecord(reader *bytes.Reader, size uint32) (Recorder, error) {
	r := &StretchbltRecord{}
	r.Record = Record{Type: EMR_STRETCHBLT, Size: size}
	return r.read(reader)
}

type StretchdibitsRecord struct {
	// brings two unused fields: XformSrc and BkColorSrc
	bitmapRecord
}

func readStretchdibitsRecord(reader *bytes.Reader, size uint32) (Recorder, error) {
	r := &StretchdibitsRecord{}
	r.Record = Record{Type: EMR_STRETCHDIBITS, Size: size}

	if err := binary.Read(reader, binary.LittleEndian, &r.Bounds); err != nil {
		return nil, err
	}

	if err := binary.Read(reader, binary.LittleEndian, &r.xDest); err != nil {
		return nil, err
	}

	if err := binary.Read(reader, binary.LittleEndian, &r.yDest); err != nil {
		return nil, err
	}

	if err := binary.Read(reader, binary.LittleEndian, &r.xSrc); err != nil {
		return nil, err
	}

	if err := binary.Read(reader, binary.LittleEndian, &r.ySrc); err != nil {
		return nil, err
	}

	if err := binary.Read(reader, binary.LittleEndian, &r.cxSrc); err != nil {
		return nil, err
	}

	if err := binary.Read(reader, binary.LittleEndian, &r.cySrc); err != nil {
		return nil, err
	}

	if err := binary.Read(reader, binary.LittleEndian, &r.offBmiSrc); err != nil {
		return nil, err
	}

	if err := binary.Read(reader, binary.LittleEndian, &r.cbBmiSrc); err != nil {
		return nil, err
	}

	if err := binary.Read(reader, binary.LittleEndian, &r.offBitsSrc); err != nil {
		return nil, err
	}

	if err := binary.Read(reader, binary.LittleEndian, &r.cbBitsSrc); err != nil {
		return nil, err
	}

	if err := binary.Read(reader, binary.LittleEndian, &r.UsageSrc); err != nil {
		return nil, err
	}

	if err := binary.Read(reader, binary.LittleEndian, &r.BitBltRasterOperation); err != nil {
		return nil, err
	}

	if err := binary.Read(reader, binary.LittleEndian, &r.cxDest); err != nil {
		return nil, err
	}

	if err := binary.Read(reader, binary.LittleEndian, &r.cyDest); err != nil {
		return nil, err
	}

	if err := r.readBitmap(reader, 80); err != nil {
		return nil, err
	}

	return r, nil
}
