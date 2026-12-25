package main

import (
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Captures a mettre dans le dossier CAPTURES : oui-*.png (remontee visible), non-*.png.
func TestCaptures(t *testing.T) {
	fs, _ := filepath.Glob(filepath.Join(os.Getenv("CAPTURES"), "*.png"))
	if len(fs) == 0 {
		t.Skip("pas de captures")
	}
	for _, f := range fs {
		h, _ := os.Open(f)
		im, _, err := image.Decode(h)
		h.Close()
		if err != nil {
			t.Fatal(err)
		}
		W, H := float64(im.Bounds().Dx()), float64(im.Bounds().Dy())
		x0, y0 := int(W*railX0), int(H*railY0)
		l, ht := int(W*(railX1-railX0)), int(H*(railY1-railY0))
		p := make([]byte, 0, l*ht*4)
		for y := 0; y < ht; y++ {
			for x := 0; x < l; x++ {
				r, g, b, _ := im.At(x0+x, y0+y).RGBA()
				p = append(p, byte(b>>8), byte(g>>8), byte(r>>8), 255)
			}
		}
		if got, want := voitRemontee(p, l, ht), strings.HasPrefix(filepath.Base(f), "oui"); got != want {
			t.Errorf("%s : %v", filepath.Base(f), got)
		} else {
			t.Logf("%s : ok", filepath.Base(f))
		}
	}
}
