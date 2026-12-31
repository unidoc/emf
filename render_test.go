package emf

import (
	"hash/crc32"
	"image"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
)

func pixels(img image.Image) []byte {
	return img.(*image.RGBA).Pix
}

// TestValidFilesPixels compares the output with checksums of the v0.3.0 output.
func TestValidFilesPixels(t *testing.T) {
	if runtime.GOARCH != "amd64" {
		t.Skip("floating-point results differ between architectures")
	}

	checksums := map[string]uint32{
		"crossing lines":      0xdbbe6663,
		"arc":                 0xe2d1e537,
		"arc scaled":          0x65c53768,
		"bezier16":            0x5ec954e4,
		"bitmap 1":            0x19313a5f,
		"bitmap 16":           0x1c67a508,
		"bitmap 24":           0xea6d483c,
		"bitmap 32":           0x80fac50a,
		"bitmap 8":            0xb9045377,
		"bitmap scaled down":  0x51a140aa,
		"bitmap top-down":     0x88cd0f0e,
		"empty bounds":        0x00000000,
		"outside the image":   0x6dc46e39,
		"pen style":           0x503cf56a,
		"polygon16":           0x51808e7b,
		"polyline16":          0x78ecdd69,
		"polypolygon16":       0xf8bbe618,
		"rectangle":           0x868f2f06,
		"saved state":         0x5c095f7d,
		"text":                0x868f2f06,
		"window and viewport": 0x035944c4,
	}

	files := validFiles()
	require.Len(t, checksums, len(files))
	for name, data := range files {
		t.Run(name, func(t *testing.T) {
			file, err := ReadFile(data)
			require.NoError(t, err)
			require.Equal(t, checksums[name], crc32.ChecksumIEEE(pixels(file.Draw())))
		})
	}
}

// TestDenseShape checks a shape that is drawn in parts, with the checksum of the v0.3.0 output.
func TestDenseShape(t *testing.T) {
	if runtime.GOARCH != "amd64" {
		t.Skip("floating-point results differ between architectures")
	}

	recs := append(rec(EMR_CREATEPEN, 1, 0, PointL{3, 0}, 0), rec(EMR_SELECTOBJECT, 1)...)
	for x := int32(0); x < 5000; x += 20 {
		recs = append(recs, rec(EMR_MOVETOEX, PointL{x, 0})...)
		recs = append(recs, rec(EMR_LINETO, PointL{4999 - x, 6999})...)
	}
	file, err := ReadFile(emfFileBounds(RectL{0, 0, 4999, 6999}, recs, strokePath()))
	require.NoError(t, err)
	ctx := file.drawContext(maxDrawWork / 8)
	require.False(t, ctx.WorkDone())
	require.Equal(t, uint32(0x3141e5f7), crc32.ChecksumIEEE(pixels(ctx.img)))
}

// TestBitmapHeaderSize checks that the bitmap data is found after longer headers.
func TestBitmapHeaderSize(t *testing.T) {
	bits := pattern(1200)
	draw := func(headerSize int) []byte {
		dib := dibHeader(20, 20, 24)
		dib.HeaderSize = uint32(headerSize)
		file, err := ReadFile(emfFile(rec(EMR_STRETCHDIBITS, RectL{0, 0, 20, 20}, PointL{}, PointL{}, SizeL{20, 20},
			80, headerSize, 80+headerSize, len(bits), 0, 0x00CC0020, SizeL{20, 20},
			dib, make([]byte, headerSize-40), bits)))
		require.NoError(t, err)
		return pixels(file.Draw())
	}

	expected := draw(40)
	for _, headerSize := range []int{108, 124} {
		require.True(t, string(expected) == string(draw(headerSize)), "header size %d", headerSize)
	}
}
