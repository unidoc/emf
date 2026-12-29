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
