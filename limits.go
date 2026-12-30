package emf

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"math"
)

const (
	// recordHeaderSize is the size of the type and size fields of a record.
	recordHeaderSize = 8

	// maxImagePixels limits the output image and each embedded bitmap.
	maxImagePixels = 1 << 27
	// maxImageSide limits each side of the output image and of embedded bitmaps.
	maxImageSide = 1 << 16

	// maxSavedPath limits the path elements copied by nested EMR_SAVEDC records.
	maxSavedPath = 1 << 22
	// savedStateSize is the size of a saved state without its path, in path elements.
	savedStateSize = 32

	// maxDrawWork limits the work of Draw, in units of about one nanosecond.
	maxDrawWork = 1 << 34

	// Costs of a source pixel of a bitmap, in the units of maxDrawWork.
	decodePixelCost = 8
	scalePixelCost  = 32

	// maxDestCoord limits the position of a bitmap in the output image.
	maxDestCoord = 1 << 30
)

// checkImageSize returns an error if an image of the given size is too large.
// Negative sizes are measured by their absolute value.
func checkImageSize(width, height int64) error {
	if width < 0 {
		width = -width
	}
	if height < 0 {
		height = -height
	}
	if width > maxImageSide || height > maxImageSide || width*height > maxImagePixels {
		return fmt.Errorf("image size %dx%d is too large", width, height)
	}
	return nil
}

// checkCount returns an error if count elements do not fit in the rest of the record.
func checkCount(reader *bytes.Reader, count uint32, elemSize int64) error {
	if int64(count)*elemSize > int64(reader.Len()) {
		return fmt.Errorf("%d elements of %d bytes do not fit in %d bytes",
			count, elemSize, reader.Len())
	}
	return nil
}

// seekRecord moves the reader to an offset counted from the start of the record.
func seekRecord(reader *bytes.Reader, offset int64) error {
	pos := offset - recordHeaderSize
	if pos < 0 || pos > reader.Size() {
		return fmt.Errorf("offset %d is outside the record", offset)
	}
	_, err := reader.Seek(pos, io.SeekStart)
	return err
}

func readPoints16(reader *bytes.Reader, count uint32) ([]PointS, error) {
	if err := checkCount(reader, count, 4); err != nil {
		return nil, err
	}
	points := make([]PointS, count)
	if err := binary.Read(reader, binary.LittleEndian, &points); err != nil {
		return nil, err
	}
	return points, nil
}

func readUint32s(reader *bytes.Reader, count uint32) ([]uint32, error) {
	if err := checkCount(reader, count, 4); err != nil {
		return nil, err
	}
	values := make([]uint32, count)
	if err := binary.Read(reader, binary.LittleEndian, &values); err != nil {
		return nil, err
	}
	return values, nil
}

// readBits reads up to size bytes, less if the record ends earlier.
func readBits(reader *bytes.Reader, size uint32) ([]byte, error) {
	n := int64(reader.Len())
	if int64(size) < n {
		n = int64(size)
	}
	bits := make([]byte, n)
	_, err := io.ReadFull(reader, bits)
	return bits, err
}

// destCoord moves a coordinate by t and keeps the result in the range of int.
func destCoord(v int32, t float64) int {
	c := int64(v) + int64(t)
	if c > maxDestCoord {
		c = maxDestCoord
	} else if c < -maxDestCoord {
		c = -maxDestCoord
	}
	return int(c)
}

// validTranslation reports whether a bitmap can be moved by t.
func validTranslation(t float64) bool {
	return math.Abs(t) <= maxDestCoord
}
