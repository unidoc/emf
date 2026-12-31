package raster

import (
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/image/math/fixed"
)

// TestFlushOverflow checks that the last cell of a shape can cause an overflow.
func TestFlushOverflow(t *testing.T) {
	const width = 4096
	r := NewRasterizer(width, maxCells/width+1)

	// each line is one cell, the last one is not saved yet
	for i := 0; i <= maxCells; i++ {
		x, y := fixed.I(i%width)+32, fixed.I(i/width)
		r.Start(fixed.Point26_6{X: x, Y: y})
		r.Add1(fixed.Point26_6{X: x, Y: y + 32})
	}
	require.False(t, r.Overflow())
	r.Flush()
	require.True(t, r.Overflow())
}
