package main

import (
	"fmt"
	"image"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Captures du dossier SHAKES : "x-y-*.png" (bouton centre en x, y) ou "rien-*.png".
func TestShake(t *testing.T) {
	fs, _ := filepath.Glob(filepath.Join(os.Getenv("SHAKES"), "*.png"))
	if len(fs) == 0 {
		t.Skip("pas de captures")
	}
	vus, rates, faux, propres := 0, 0, 0, 0
	var pire time.Duration
	for _, f := range fs {
		h, _ := os.Open(f)
		im, _, err := image.Decode(h)
		h.Close()
		if err != nil {
			t.Fatal(err)
		}
		W, H := im.Bounds().Dx(), im.Bounds().Dy()
		p := make([]byte, 0, W*H*4)
		for y := 0; y < H; y++ {
			for x := 0; x < W; x++ {
				r, g, b, _ := im.At(x, y).RGBA()
				p = append(p, byte(b>>8), byte(g>>8), byte(r>>8), 255)
			}
		}
		d := time.Now()
		x, y, ok := trouverShake(p, W, H)
		if e := time.Since(d); e > pire {
			pire = e
		}
		var vx, vy int
		if n, _ := fmt.Sscanf(filepath.Base(f), "%d-%d-", &vx, &vy); n == 2 {
			if ok && math.Hypot(float64(x-vx), float64(y-vy)) < float64(H)*.03 {
				vus++
			} else {
				rates++
				t.Logf("rate %s : %v %d %d", filepath.Base(f), ok, x, y)
			}
		} else if ok {
			faux++
			t.Logf("fausse alerte %s : %d %d", filepath.Base(f), x, y)
		} else {
			propres++
		}
	}
	t.Logf("vus %d, rates %d, fausses alertes %d sur %d, pire temps %v", vus, rates, faux, faux+propres, pire)
	if faux > 0 || rates*10 > vus {
		t.Fail()
	}
}
