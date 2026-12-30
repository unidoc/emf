package downscale

import (
	"image"
	"math/rand"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/image/draw"
)

// TestImage compares the result with golang.org/x/image/draw.
func TestImage(t *testing.T) {
	rnd := rand.New(rand.NewSource(1))
	for i := 0; i < 300; i++ {
		sw, sh := 1+rnd.Intn(150), 1+rnd.Intn(150)
		dw, dh := 1+rnd.Intn(sw), 1+rnd.Intn(sh)

		var src image.Image
		if i%2 == 0 {
			img := image.NewRGBA(image.Rect(0, 0, sw, sh))
			rnd.Read(img.Pix)
			for p := 3; p < len(img.Pix); p += 4 {
				img.Pix[p] = 0xff
			}
			src = img
		} else {
			img := image.NewGray(image.Rect(0, 0, sw, sh))
			rnd.Read(img.Pix)
			src = img
		}

		expected := image.NewRGBA(image.Rect(0, 0, dw, dh))
		draw.CatmullRom.Scale(expected, expected.Bounds(), src, src.Bounds(), draw.Over, nil)
		require.True(t, string(expected.Pix) == string(Image(src, dw, dh, expected.Rect).Pix), "%dx%d to %dx%d", sw, sh, dw, dh)

		visible := image.Rect(rnd.Intn(dw), rnd.Intn(dh), dw, dh)
		part := Image(src, dw, dh, visible)
		require.Equal(t, visible, part.Rect)
		for y := visible.Min.Y; y < visible.Max.Y; y++ {
			for x := visible.Min.X; x < visible.Max.X; x++ {
				require.Equal(t, expected.RGBAAt(x, y), part.RGBAAt(x, y))
			}
		}
	}
}
