package main

import "testing"

// decor fabrique une image BGRA : un fond en degrade, et des cases claires par-dessus.
func decor(l, h, fond int, cases bool) []byte {
	p := make([]byte, l*h*4)
	for y := 0; y < h; y++ {
		for x := 0; x < l; x++ {
			v := byte(fond + (x*7+y*13)%23)
			if cases && x/4%12 < 9 && y > 8 && y < h-8 && (x/4%12 == 0 || x/4%12 == 8 || y < 12 || y > h-12) {
				v = 200
			}
			for c := 0; c < 3; c++ {
				p[(y*l+x)*4+c] = v
			}
		}
	}
	return p
}

func TestRessemblance(t *testing.T) {
	const l, h = 768, 68
	ref := empreinte(decor(l, h, 40, true), l, h, 3)
	if r := ressemblance(ref, empreinte(decor(l, h, 70, true), l, h, 3)); r < objetsVisible {
		t.Errorf("barre d'objets non reconnue : %.2f", r)
	}
	if r := ressemblance(ref, empreinte(decor(l, h, 40, false), l, h, 3)); r > objetsCaches {
		t.Errorf("barre d'objets vue a tort : %.2f", r)
	}
	if r := ressemblance(ref, empreinte(decor(l/2, h, 40, true), l/2, h, 3)); r != 0 {
		t.Errorf("tailles differentes : %.2f", r)
	}
	if r := ressemblance(nil, ref); r != 0 {
		t.Errorf("sans reference : %.2f", r)
	}
}

func TestFinPrise(t *testing.T) {
	type vue struct {
		n         int
		remontee  bool
		objets    float64
		finiAvant int // nombre de vues avant la fin, 0 = pas finie
	}
	for nom, vues := range map[string][]vue{
		"barre d'objets revenue":   {{30, true, 0, 0}, {10, false, 1, 2}},
		"barre qui disparait":      {{30, true, 0, 0}, {20, false, 0, 0}, {10, true, 0, 0}, {10, false, 1, 2}},
		"encore visible en fondu":  {{30, true, 0, 0}, {10, true, 1, 0}, {5, false, 1, 1}},
		"objets toujours affiches": {{30, true, 1, 0}, {40, false, 1, absencesMax}},
		"objets jamais reconnus":   {{30, true, 0, 0}, {40, false, 0, absencesMax}},
		"objets a moitie reconnus": {{30, true, .5, 0}, {40, false, .5, absencesMax}},
	} {
		var f finPrise
		for i, v := range vues {
			fini := 0
			for n := 1; n <= v.n && fini == 0; n++ {
				if f.finie(v.remontee, v.objets) {
					fini = n
				}
			}
			if fini != v.finiAvant {
				t.Errorf("%s, partie %d : finie apres %d vues au lieu de %d", nom, i, fini, v.finiAvant)
			}
		}
	}
}
