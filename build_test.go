package emf

import (
	"bytes"
	"encoding/binary"
	"math"
)

// le encodes values as little-endian. Untyped integers are written as 32 bits.
func le(values ...interface{}) []byte {
	buf := new(bytes.Buffer)
	for _, v := range values {
		if n, ok := v.(int); ok {
			v = uint32(n)
		}
		if err := binary.Write(buf, binary.LittleEndian, v); err != nil {
			panic(err)
		}
	}
	return buf.Bytes()
}

// rec builds a record with a correct size.
func rec(typ uint32, values ...interface{}) []byte {
	data := le(values...)
	return append(le(typ, len(data)+8), data...)
}

// sizedRec builds a record with the given size field.
func sizedRec(typ uint32, size int, values ...interface{}) []byte {
	return append(le(typ, size), le(values...)...)
}

func header(bounds RectL) []byte {
	return rec(EMR_HEADER, bounds, RectL{0, 0, 1000, 1000}, ENHMETA_SIGNATURE, 0x10000,
		0, 0, uint16(1), uint16(0), 0, 0, 0, SizeL{1920, 1080}, SizeL{508, 286})
}

func eof() []byte {
	return rec(EMR_EOF, 0, 0, 20)
}

// emfFile builds a file with a 100x100 image.
func emfFile(recs ...[]byte) []byte {
	return emfFileBounds(RectL{0, 0, 99, 99}, recs...)
}

func emfFileBounds(bounds RectL, recs ...[]byte) []byte {
	data := header(bounds)
	for _, r := range recs {
		data = append(data, r...)
	}
	return append(data, eof()...)
}

func points16(typ uint32, points ...PointS) []byte {
	return rec(typ, RectL{}, len(points), points)
}

func arc() []byte {
	return rec(EMR_ARC, RectL{10, 10, 90, 90}, PointL{90, 50}, PointL{10, 50})
}

func strokePath() []byte {
	return rec(EMR_STROKEPATH, RectL{})
}

func scale(s float64) []byte {
	return rec(EMR_SETWORLDTRANSFORM, XForm{M11: float32(s), M22: float32(s)})
}

func text(chars, offString, offDx int, data []byte) []byte {
	return rec(EMR_EXTTEXTOUTW, RectL{}, 1, float32(1), float32(1),
		PointL{10, 10}, chars, offString, 0, RectL{}, offDx, data)
}

func dibHeader(width, height int32, bitCount uint16) BitmapInfoHeader {
	return BitmapInfoHeader{HeaderSize: 40, Width: width, Height: height, Planes: 1, BitCount: bitCount}
}

// stretchDIBits builds a record with cbBits in the data length field.
func stretchDIBits(bounds RectL, dib BitmapInfoHeader, cbBits int, bits []byte) []byte {
	return rec(EMR_STRETCHDIBITS, bounds, PointL{}, PointL{}, SizeL{dib.Width, dib.Height},
		80, 40, 120, cbBits, 0, 0x00CC0020, SizeL{bounds.Width(), bounds.Height()}, dib, bits)
}

// bitmapAt builds an EMR_STRETCHDIBITS record with the given header and data offsets.
func bitmapAt(offBmi, cbBmi, offBits int, data []byte) []byte {
	return rec(EMR_STRETCHDIBITS, RectL{0, 0, 50, 50}, PointL{}, PointL{}, SizeL{1, 1},
		offBmi, cbBmi, offBits, 4, 0, 0x00CC0020, SizeL{50, 50}, data)
}

func bitBlt(bounds RectL, dib BitmapInfoHeader, cbBits int, bits []byte) []byte {
	return rec(EMR_BITBLT, bounds, PointL{}, SizeL{bounds.Width(), bounds.Height()}, 0x00CC0020,
		PointL{}, XForm{M11: 1, M22: 1}, 0, 0, 100, 40, 140, cbBits, dib, bits)
}

func stretchBlt(bounds RectL, dib BitmapInfoHeader, cbBits int, bits []byte) []byte {
	return rec(EMR_STRETCHBLT, bounds, PointL{}, SizeL{bounds.Width(), bounds.Height()}, 0x00CC0020,
		PointL{}, XForm{M11: 1, M22: 1}, 0, 0, 108, 40, 148, cbBits, SizeL{dib.Width, dib.Height}, dib, bits)
}

func extCreatePen(style, cbBits, styleEntries int, data ...interface{}) []byte {
	return rec(EMR_EXTCREATEPEN, append([]interface{}{1, 52, 40, 92, cbBits,
		style, 3, 0, ColorRef{Red: 200}, 0, styleEntries}, data...)...)
}

func pattern(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i*37 + i/7)
	}
	return b
}

// validFiles are well-formed files that cover the drawing records.
func validFiles() map[string][]byte {
	pen := rec(EMR_CREATEPEN, 1, 0, PointL{4, 0}, ColorRef{Red: 255})
	brush := rec(EMR_CREATEBRUSHINDIRECT, 2, 0, ColorRef{Blue: 200, Green: 100}, 0)
	selected := append(append(append(pen, brush...), rec(EMR_SELECTOBJECT, 1)...), rec(EMR_SELECTOBJECT, 2)...)

	crossing := make([]PointS, 400)
	for i := range crossing {
		crossing[i] = PointS{int16(i * 7919 % 600), int16(i % 2 * 400)}
	}

	return map[string][]byte{
		"crossing lines": emfFileBounds(RectL{0, 0, 599, 399}, selected, points16(EMR_POLYGON16, crossing...)),
		"rectangle":      emfFile(selected, rec(EMR_RECTANGLE, RectL{10, 20, 80, 70})),
		"polygon16":      emfFile(selected, points16(EMR_POLYGON16, PointS{5, 5}, PointS{95, 30}, PointS{40, 90})),
		"outside the image": emfFile(selected,
			points16(EMR_POLYGON16, PointS{-3000, -10}, PointS{4000, 60}, PointS{45, 32000})),
		"polyline16": emfFile(selected,
			points16(EMR_POLYLINE16, PointS{5, 5}, PointS{95, 30}, PointS{40, 90}),
			points16(EMR_POLYLINETO16, PointS{10, 60}, PointS{70, 70}), strokePath()),
		"bezier16": emfFile(selected,
			points16(EMR_POLYBEZIER16, PointS{5, 50}, PointS{20, -40}, PointS{70, 150}, PointS{90, 50}),
			points16(EMR_POLYBEZIERTO16, PointS{80, 10}, PointS{20, 10}, PointS{5, 50}),
			rec(EMR_FILLPATH, RectL{})),
		"polypolygon16": emfFile(selected, rec(EMR_POLYPOLYGON16, RectL{}, 3, 7, 4, 0, 3,
			[]PointS{{5, 5}, {95, 5}, {95, 95}, {5, 95}, {30, 30}, {70, 30}, {50, 80}})),
		"arc":        emfFile(selected, arc()),
		"arc scaled": emfFile(selected, scale(0.5), arc(), scale(200), arc()),
		"window and viewport": emfFileBounds(RectL{-10, -20, 189, 129}, selected,
			rec(EMR_SETMAPMODE, MM_ANISOTROPIC), rec(EMR_SETWINDOWEXTEX, SizeL{1000, 1000}),
			rec(EMR_SETVIEWPORTEXTEX, SizeL{150, 120}), rec(EMR_RECTANGLE, RectL{100, 100, 900, 800}), arc()),
		"saved state": emfFile(rec(EMR_SAVEDC), selected, rec(EMR_MOVETOEX, PointL{10, 10}),
			rec(EMR_SAVEDC), rec(EMR_LINETO, PointL{90, 20}), strokePath(), rec(EMR_RESTOREDC, -1),
			rec(EMR_LINETO, PointL{20, 90}), strokePath(), rec(EMR_RESTOREDC, -1),
			rec(EMR_RECTANGLE, RectL{60, 60, 80, 80})),
		"text": emfFile(selected, text(3, 76, 84, le([]uint16{'a', 'b', 'c', 0}, 5, 5, 5)),
			rec(EMR_RECTANGLE, RectL{10, 20, 80, 70})),
		"pen style": emfFile(rec(EMR_EXTCREATEPEN, 1, 0, 0, 0, 0,
			PS_USERSTYLE, 3, 0, ColorRef{Red: 200}, 0, 2, 5, 5), rec(EMR_SELECTOBJECT, 1), arc()),
		"bitmap 1":  emfFile(bitBlt(RectL{10, 10, 43, 30}, dibHeader(33, 20, 1), 160, pattern(160))),
		"bitmap 8":  emfFile(stretchDIBits(RectL{10, 10, 43, 30}, dibHeader(33, 20, 8), 720, pattern(720))),
		"bitmap 16": emfFile(stretchDIBits(RectL{10, 10, 43, 30}, dibHeader(33, 20, 16), 1360, pattern(1360))),
		"bitmap 24": emfFile(stretchBlt(RectL{10, 10, 43, 30}, dibHeader(33, 20, 24), 2000, pattern(2000))),
		"bitmap 32": emfFile(stretchDIBits(RectL{10, 10, 43, 30}, dibHeader(33, 20, 32), 2640, pattern(2640))),
		"bitmap scaled down": emfFile(rec(EMR_SETWORLDTRANSFORM, XForm{1, 0, 0, 1, 7, 9}),
			stretchDIBits(RectL{10, 10, 40, 35}, dibHeader(120, 90, 24), 32400, pattern(32400))),
		"bitmap top-down": emfFile(
			stretchDIBits(RectL{10, 10, 20, 20}, dibHeader(33, -20, 8), 720, pattern(720))),
		"empty bounds": emfFileBounds(RectL{0, 0, -1, -1}, arc()),
	}
}

func inf() float64 {
	return math.Inf(1)
}
