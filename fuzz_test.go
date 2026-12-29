//go:build go1.18
// +build go1.18

package emf

import (
	"testing"
	"time"
)

func FuzzReadFileDraw(f *testing.F) {
	for _, data := range validFiles() {
		f.Add(data)
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		timer := time.AfterFunc(10*time.Second, func() {
			panic("ReadFile or Draw does not return")
		})
		defer timer.Stop()

		file, err := ReadFile(data)
		if err != nil {
			return
		}
		// large images make the fuzzing slow
		if w, h := file.Header.imageSize(); w*h > 1<<20 {
			return
		}
		file.drawContext(1 << 30)
	})
}
