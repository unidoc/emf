package emf

import (
	"bytes"
	"math"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// readAndDraw fails the test if ReadFile and Draw do not finish in time.
// It returns the pixels, or the error of ReadFile, and the allocated bytes.
func readAndDraw(t *testing.T, data []byte) (pix []byte, allocated uint64, err error) {
	t.Helper()

	type result struct {
		pix      []byte
		err      error
		panicked interface{}
	}
	done := make(chan result, 1)

	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	go func() {
		var r result
		defer func() {
			r.panicked = recover()
			done <- r
		}()
		var file *EmfFile
		if file, r.err = ReadFile(data); r.err == nil {
			r.pix = pixels(file.Draw())
		}
	}()

	select {
	case r := <-done:
		runtime.ReadMemStats(&after)
		require.Nil(t, r.panicked)
		return r.pix, after.TotalAlloc - before.TotalAlloc, r.err
	case <-time.After(20 * time.Second):
		t.Fatal("ReadFile or Draw does not return")
		return nil, 0, nil
	}
}

const huge = 64 << 20

func TestMalformedRejected(t *testing.T) {
	valid := emfFile()

	files := map[string][]byte{
		"empty file":         nil,
		"no header":          eof(),
		"header not first":   append(rec(EMR_SAVEDC), valid...),
		"header size 0":      append(sizedRec(EMR_HEADER, 0, header(RectL{0, 0, 99, 99})[8:]), eof()...),
		"second header":      emfFile(header(RectL{0, 0, 99, 99})),
		"record size 0":      emfFile(sizedRec(EMR_SAVEDC, 0)),
		"record size 7":      emfFile(sizedRec(EMR_SETROP2, 7, 0)),
		"record past end":    emfFile(sizedRec(EMR_SETROP2, 1000, 0)),
		"record size max":    emfFile(sizedRec(EMR_COMMENT, 0xFFFFFFFF, 0)),
		"record too short":   emfFile(rec(EMR_RECTANGLE, 1, 2)),
		"truncated file":     valid[:len(valid)-4],
		"polygons":           emfFile(rec(EMR_POLYPOLYGON16, RectL{}, huge, 1, 1, PointS{})),
		"polypolygon points": emfFile(rec(EMR_POLYPOLYGON16, RectL{}, 1, huge, 1, PointS{})),
		"pen style entries":  emfFile(extCreatePen(PS_USERSTYLE, 0, huge)),
		"image 65536x65536":  emfFileBounds(RectL{0, 0, 65535, 65535}),
		"image 65537x1":      emfFileBounds(RectL{0, 0, 65536, 0}),
		"image 1x8388608":    emfFileBounds(RectL{0, 0, 0, 1<<23 - 1}),
		"image size max":     emfFileBounds(RectL{-1 << 31, -1 << 31, 1<<31 - 1, 1<<31 - 1}),
		"image inverted":     emfFileBounds(RectL{1<<31 - 1, 1<<31 - 1, -1 << 31, -1 << 31}),
	}
	for name, typ := range map[string]uint32{
		"polybezier16": EMR_POLYBEZIER16, "polygon16": EMR_POLYGON16, "polyline16": EMR_POLYLINE16,
		"polybezierto16": EMR_POLYBEZIERTO16, "polylineto16": EMR_POLYLINETO16,
	} {
		files[name+" count"] = emfFile(rec(typ, RectL{}, huge, PointS{}))
		files[name+" count max"] = emfFile(rec(typ, RectL{}, 0xFFFFFFFF, PointS{}))
	}

	for name, data := range files {
		t.Run(name, func(t *testing.T) {
			_, allocated, err := readAndDraw(t, data)
			require.Error(t, err)
			require.Less(t, allocated, uint64(1<<20))
		})
	}
}

func TestMalformedSkipped(t *testing.T) {
	bounds := RectL{0, 0, 50, 50}
	p := PointS{50, 50}

	records := map[string][]byte{
		"polyline16 empty":      points16(EMR_POLYLINE16),
		"polygon16 empty":       points16(EMR_POLYGON16),
		"polybezier16 empty":    points16(EMR_POLYBEZIER16),
		"polybezier16 2 points": points16(EMR_POLYBEZIER16, p, p),
		"polybezier16 3 points": points16(EMR_POLYBEZIER16, p, p, p),
		"polybezierto16 1":      points16(EMR_POLYBEZIERTO16, p),
		"polybezierto16 5":      points16(EMR_POLYBEZIERTO16, p, p, p, p, p),
		"polygons over total":   rec(EMR_POLYPOLYGON16, RectL{}, 2, 3, 3, 1, []PointS{p, p, p}),
		"polygon count max":     rec(EMR_POLYPOLYGON16, RectL{}, 2, 3, 0xFFFFFFFF, 4, []PointS{p, p, p}),
		"empty last polygon":    rec(EMR_POLYPOLYGON16, RectL{}, 2, 1, 1, 0, p),
		"bitmap no data":        stretchDIBits(bounds, dibHeader(20, 20, 24), 0, nil),
		"bitmap little data":    stretchDIBits(bounds, dibHeader(20, 20, 32), 100, make([]byte, 100)),
		"bitmap data length":    stretchDIBits(bounds, dibHeader(20, 20, 8), 0xFFFFFFFF, make([]byte, 100)),
		"bitblt data length":    bitBlt(bounds, dibHeader(20, 20, 1), 0xFFFFFFFF, make([]byte, 10)),
		"stretchblt length":     stretchBlt(bounds, dibHeader(20, 20, 16), 1<<28, make([]byte, 10)),
		"bitmap negative width": stretchDIBits(bounds, dibHeader(-20, 20, 24), 1200, make([]byte, 1200)),
		"bitmap zero size":      stretchDIBits(bounds, dibHeader(0, 0, 24), 0, nil),
		"bitmap 8000x8000":      stretchDIBits(bounds, dibHeader(8000, 8000, 32), 4, make([]byte, 4)),
		"bitmap top-down":       stretchDIBits(bounds, dibHeader(8000, -8000, 8), 4, make([]byte, 4)),
		"bitmap size max":       stretchDIBits(bounds, dibHeader(1<<31-1, -1<<31, 32), 4, make([]byte, 4)),
		"text offString 0":      text(4, 0, 76, make([]byte, 24)),
		"text offDx small":      text(4, 76, 4, make([]byte, 24)),
		"text offDx outside":    text(4, 76, 0xFFFFFFFF, make([]byte, 24)),
		"text length":           text(huge, 76, 84, make([]byte, 24)),
		"text length max":       text(0xFFFFFFFF, 76, 84, make([]byte, 24)),
		"text without rectangle": rec(EMR_EXTTEXTOUTW, RectL{}, 1, float32(1), float32(1),
			PointL{10, 10}, 4, 60, ETO_NO_RECT, 68, []uint16{'a', 'b', 'c', 'd'}, 5, 5, 5, 5),
		"text without rectangle, empty": rec(EMR_EXTTEXTOUTW, RectL{}, 1, float32(1), float32(1),
			PointL{10, 10}, 0, 60, ETO_NO_RECT, 60),
		"bitblt without source": rec(EMR_BITBLT, bounds, PointL{}, SizeL{50, 50}, 0x00F00021,
			PointL{}, XForm{M11: 1, M22: 1}, 0, 0, 100, 0, 100, 0),
		"bitmap header outside": rec(EMR_BITBLT, make([]byte, 76), 1000, 40, 140, 4),
		"bitmap header offset":  rec(EMR_BITBLT, make([]byte, 76), 4, 40, 140, 4),
		"bitmap header cut":     rec(EMR_BITBLT, make([]byte, 76), 100, 40, 100, 4, 40, 1),
		"bitmap data outside":   bitmapAt(80, 40, 1000, make([]byte, 60)),
		"bitmap data offset":    bitmapAt(80, 40, 4, make([]byte, 60)),
		"bitmap core header":    bitmapAt(80, 12, 92, le(12, uint16(1), uint16(1), uint16(1), uint16(24), 0)),
		"text offsets 0":        text(0, 0, 0, nil),
		"pen without bits":      rec(EMR_EXTCREATEPEN, 1, 52, 40, 0, 0, 0, 3, 0, 0, 0, 0),
		"pen data offset":       rec(EMR_EXTCREATEPEN, 1, 52, 40, 0xFFFFFFFF, 4, 0, 3, 0, 0, 0, 0),
		"pen data length":       extCreatePen(0, 0xFFFFFFFF, 0, make([]byte, 60)),
	}

	rectangle := rec(EMR_RECTANGLE, RectL{10, 20, 80, 70})
	expected, _, err := readAndDraw(t, emfFile(rectangle))
	require.NoError(t, err)

	for name, record := range records {
		t.Run(name, func(t *testing.T) {
			pix, allocated, err := readAndDraw(t, emfFile(record, rectangle))
			require.NoError(t, err)
			require.True(t, string(expected) == string(pix), "the record changes the image")
			require.Less(t, allocated, uint64(1<<20))
		})
	}
}

// TestExtremeCoordinates checks that drawing ends for coordinates outside the range of the rasterizer.
func TestExtremeCoordinates(t *testing.T) {
	repeat := func(n int, recs ...[]byte) []byte {
		var data []byte
		for i := 0; i < n; i++ {
			for _, r := range recs {
				data = append(data, r...)
			}
		}
		return data
	}
	window := repeat(20, rec(EMR_SETWINDOWEXTEX, SizeL{1, 1}), rec(EMR_SETVIEWPORTEXTEX, SizeL{30000, 30000}))
	zigzag := points16(EMR_POLYGON16, PointS{-32768, -32768}, PointS{32767, 32767}, PointS{32767, -32768}, PointS{-32768, 32767})
	box := rec(EMR_RECTANGLE, RectL{-1 << 31, -1 << 31, 1<<31 - 1, 1<<31 - 1})
	bitmap := bitBlt(RectL{-1 << 31, 0, 1<<31 - 1, 5}, dibHeader(20, 20, 32), 1600, make([]byte, 1600))
	hugeArc := rec(EMR_ARC, RectL{-1 << 30, -1 << 30, 1 << 30, 1 << 30}, PointL{1, 0}, PointL{1, 1 << 30})

	files := map[string][]byte{
		"arc window":      emfFile(rec(EMR_SETMAPMODE, MM_ANISOTROPIC), window, arc()),
		"zigzag window":   emfFile(rec(EMR_SETMAPMODE, MM_ANISOTROPIC), window, zigzag),
		"zero window":     emfFile(rec(EMR_SETVIEWPORTEXTEX, SizeL{}), rec(EMR_SETWINDOWEXTEX, SizeL{}), arc(), zigzag),
		"box":             emfFile(box),
		"huge arc":        emfFile(hugeArc),
		"wide pen":        emfFile(rec(EMR_CREATEPEN, 1, 0, PointL{1<<31 - 1, 0}, 0), rec(EMR_SELECTOBJECT, 1), arc(), zigzag),
		"bitmap":          emfFile(bitmap),
		"bitmap far":      emfFile(rec(EMR_SETWORLDTRANSFORM, XForm{1, 0, 0, 1, 1e30, float32(inf())}), bitmap),
		"close and curve": emfFile(rec(EMR_ENDPATH), points16(EMR_POLYBEZIERTO16, PointS{1, 1}, PointS{2, 2}, PointS{3, 3}), strokePath()),
	}
	for name, s := range map[string]float64{
		"1000": 1000, "1e5": 1e5, "1e12": 1e12, "1e30": 1e30, "inf": inf(), "nan": inf() - inf(), "0": 0, "-1e12": -1e12,
	} {
		files["arc scale "+name] = emfFile(scale(s), arc())
		files["zigzag scale "+name] = emfFile(scale(s), zigzag)
	}

	for name, data := range files {
		t.Run(name, func(t *testing.T) {
			_, allocated, err := readAndDraw(t, data)
			require.NoError(t, err)
			require.Less(t, allocated, uint64(16<<20))
		})
	}
}

// TestScaledPolygon checks that clipping keeps the shape: the diagonal of the
// square crosses the image from corner to corner.
func TestScaledPolygon(t *testing.T) {
	triangle := points16(EMR_POLYGON16, PointS{-100, -100}, PointS{100, 100}, PointS{-100, 100})
	pix, _, err := readAndDraw(t, emfFile(scale(1e6), rec(EMR_SELECTOBJECT, NULL_PEN), triangle))
	require.NoError(t, err)

	alpha := func(x, y int) byte { return pix[(y*100+x)*4+3] }
	for i := 5; i < 95; i++ {
		require.EqualValues(t, 255, alpha(i-3, i), "below the diagonal at %d", i)
		require.EqualValues(t, 0, alpha(i+3, i), "above the diagonal at %d", i)
	}
}

func TestSavedStates(t *testing.T) {
	points := make([]PointS, 20000)
	recs := points16(EMR_POLYLINE16, points...)
	for i := 0; i < 20000; i++ {
		recs = append(recs, rec(EMR_SAVEDC)...)
	}
	for i := 0; i < 20000; i++ {
		recs = append(recs, rec(EMR_RESTOREDC, -1)...)
	}

	_, allocated, err := readAndDraw(t, emfFile(recs))
	require.NoError(t, err)
	require.Less(t, allocated, uint64(128<<20))
}

// TestDrawWork checks that small files with a lot of drawing work stop at the limit.
func TestDrawWork(t *testing.T) {
	const maxWork = 1 << 28

	lines := make([]PointS, 2000)
	for i := range lines {
		lines[i] = PointS{int16(i%2) * 32767, int16(i * 7919 % 1024)}
	}
	var rectangles, curves, saves []byte
	for i := 0; i < 5000; i++ {
		rectangles = append(rectangles, rec(EMR_RECTANGLE, RectL{0, 0, 1999, 1999})...)
		curves = append(curves, rec(EMR_LINETO, PointL{1<<31 - 1, -1 << 31})...)
		curves = append(curves, points16(EMR_POLYBEZIERTO16, PointS{0, 5}, PointS{90, -5}, PointS{50, 50})...)
		saves = append(saves, rec(EMR_SAVEDC)...)
		saves = append(saves, rec(EMR_RESTOREDC, -1)...)
	}
	var arcs, bitmaps []byte
	bitmap := stretchDIBits(RectL{0, 0, 50, 50}, dibHeader(8192, 1024, 1), 1<<20, make([]byte, 1<<20))
	for i := 0; i < 1000; i++ {
		arcs = append(arcs, arc()...)
	}
	for i := 0; i < 20; i++ {
		bitmaps = append(bitmaps, bitmap...)
	}
	// lines between y = -1 and y = 0 are rounded to row 0
	above := make([]PointS, 3000)
	for i := range above {
		above[i] = PointS{int16(i%2*65535 - 32768), int16(i % 2)}
	}
	files := map[string][]byte{
		"row above":  emfFile(rec(EMR_SETWORLDTRANSFORM, XForm{2, 0, 0, 0.5, 0, -0.9}), points16(EMR_POLYLINE16, above...), rec(EMR_FILLPATH, RectL{})),
		"row edge":   emfFile(rec(EMR_SETWORLDTRANSFORM, XForm{2, 0, 0, 0.02, 0, -1}), points16(EMR_POLYLINE16, above...), rec(EMR_FILLPATH, RectL{})),
		"nan arcs":   emfFile(scale(math.NaN()), arcs),
		"bitmaps":    emfFile(bitmaps),
		"lines":      emfFileBounds(RectL{0, 0, 32767, 1023}, points16(EMR_POLYLINE16, lines...), rec(EMR_FILLPATH, RectL{})),
		"rectangles": emfFileBounds(RectL{0, 0, 1999, 1999}, rectangles),
		"curves":     emfFile(curves, strokePath()),
		"saves":      emfFile(points16(EMR_POLYLINE16, make([]PointS, 30000)...), saves),
	}

	for name, data := range files {
		t.Run(name, func(t *testing.T) {
			file, err := ReadFile(data)
			require.NoError(t, err)
			ctx := file.drawContext(maxWork)
			require.True(t, ctx.WorkDone())
		})
	}
}

// TestBitmapsNotDrawn checks that bitmaps that are not drawn do not use the work limit.
func TestBitmapsNotDrawn(t *testing.T) {
	unsupported := stretchDIBits(RectL{0, 0, 50, 50}, dibHeader(8192, 8192, 0), 4, make([]byte, 4))
	outside := stretchDIBits(RectL{200, 200, 250, 250}, dibHeader(8192, 64, 1), 1<<16, make([]byte, 1<<16))
	var recs []byte
	for i := 0; i < 40; i++ {
		recs = append(append(recs, unsupported...), outside...)
	}
	file, err := ReadFile(emfFile(recs))
	require.NoError(t, err)
	require.False(t, file.drawContext(1<<20).WorkDone())
}

// TestScaledBitmapMemory checks that scaling to a large rectangle uses memory for the visible part.
func TestScaledBitmapMemory(t *testing.T) {
	bitmap := stretchDIBits(RectL{0, 0, 2040, 2040}, dibHeader(2048, 2048, 1), 1<<19, make([]byte, 1<<19))
	_, allocated, err := readAndDraw(t, emfFile(bitmap))
	require.NoError(t, err)
	require.Less(t, allocated, uint64(32<<20))
}

// TestManyCurves checks that a curve stays smooth after many other curves in the path.
func TestManyCurves(t *testing.T) {
	above := []PointS{{-32768, -32768}}
	for i := 0; i < 4500; i++ {
		above = append(above, PointS{32767, -32768}, PointS{-32768, -100}, PointS{int16(i%2*65535 - 32768), -100})
	}
	curve := points16(EMR_POLYBEZIER16, PointS{5, 50}, PointS{20, -40}, PointS{70, 150}, PointS{90, 50})
	fill := rec(EMR_FILLPATH, RectL{})

	expected, _, err := readAndDraw(t, emfFile(curve, fill))
	require.NoError(t, err)
	pix, _, err := readAndDraw(t, emfFile(points16(EMR_POLYBEZIER16, above...), curve, fill))
	require.NoError(t, err)
	require.True(t, string(expected) == string(pix), "the curve is not smooth")
}

// TestEmptySavedStates checks that saved states without a path are limited.
func TestEmptySavedStates(t *testing.T) {
	recs := bytes.Repeat(rec(EMR_SAVEDC), 1<<20)
	file, err := ReadFile(emfFile(recs))
	require.NoError(t, err)
	ctx := file.drawContext(maxDrawWork)
	require.LessOrEqual(t, len(ctx.savedSizes), maxSavedPath/savedStateSize)
	require.Equal(t, 1<<20, len(ctx.savedSizes)+ctx.skippedSaves)
}

// TestLargePage checks that a page of a high-resolution printer is accepted.
func TestLargePage(t *testing.T) {
	// A3 at 600 dpi
	_, err := ReadFile(emfFileBounds(RectL{0, 0, 7015, 9920}))
	require.NoError(t, err)
	// the limit
	_, err = ReadFile(emfFileBounds(RectL{0, 0, 8191, 16383}))
	require.NoError(t, err)
	_, err = ReadFile(emfFileBounds(RectL{0, 0, 8191, 16384}))
	require.Error(t, err)
}

func TestDrawWithoutHeader(t *testing.T) {
	require.True(t, new(EmfFile).Draw().Bounds().Empty())
}
