package main

import "math"

// Forme du bouton SHAKE, mesuree sur le jeu, en fraction du rayon de son cercle
// blanc : texte de 0,74 x 0,19 au centre, rien d'autre entre le texte et le cercle.
const (
	shakeRMin, shakeRMax = 0.038, 0.088 // rayon, en fraction de la hauteur du jeu
	shakeAngles          = 40
	cMin, vMin           = 85, 72 // part du cercle vue et part vide exigees, en %
)

// trouverShake cherche le bouton SHAKE dans une image BGRA de tout le jeu et rend
// son centre, en pixels de l'image.
func trouverShake(pix []byte, larg, haut int) (int, int, bool) {
	if larg < 200 || haut < 200 || len(pix) < larg*haut*4 {
		return 0, 0, false
	}
	k := (haut + 799) / 800 // on travaille sur 800 lignes au plus
	W, H := larg/k, haut/k
	gris := make([]byte, W*H)
	for y := 0; y < H; y++ {
		for x := 0; x < W; x++ {
			s := 0
			for dy := 0; dy < k; dy++ {
				i := ((y*k+dy)*larg + x*k) * 4
				for dx := 0; dx < k; dx++ {
					s += int(pix[i]) + 2*int(pix[i+1]) + int(pix[i+2])
					i += 4
				}
			}
			gris[y*W+x] = byte(s / (4 * k * k))
		}
	}

	// traits clairs et fins : ce qui depasse une fois les details de 5 px effaces
	fond := filtre(filtre(gris, W, H, false), W, H, true)
	trait := make([]bool, W*H)
	somme := make([]int32, (W+1)*(H+1)) // image integrale des traits
	for y := 0; y < H; y++ {
		var l int32
		for x := 0; x < W; x++ {
			i := y*W + x
			if int(gris[i])-int(fond[i]) > 14 {
				trait[i] = true
				l++
			}
			somme[(y+1)*(W+1)+x+1] = somme[y*(W+1)+x+1] + l
		}
	}
	part := func(x0, y0, x1, y1 int) float64 { // part de traits dans un rectangle
		if x0 < 0 || y0 < 0 || x1 > W || y1 > H {
			return -1
		}
		n := somme[y1*(W+1)+x1] - somme[y0*(W+1)+x1] - somme[y1*(W+1)+x0] + somme[y0*(W+1)+x0]
		return float64(n) / float64((x1-x0)*(y1-y0))
	}
	pres := func(x, y int) bool { // un trait a 1 px pres
		if x < 1 || y < 1 || x >= W-1 || y >= H-1 {
			return false
		}
		for j := y - 1; j <= y+1; j++ {
			i := j*W + x
			if trait[i-1] || trait[i] || trait[i+1] {
				return true
			}
		}
		return false
	}
	var cs, sn [shakeAngles]float64
	for a := range cs {
		sn[a], cs[a] = math.Sincos(2 * math.Pi * (float64(a) + .5) / shakeAngles)
	}

	// note le bouton centre en (cx, cy) de rayon r ; 0 si ce n'en est pas un
	noter := func(cx, cy int, r float64) float64 {
		tx, ty := int(.74*r), int(.2*r)
		t := part(cx-tx, cy-ty, cx+tx+1, cy+ty+1)
		if t < .22 || t > .8 {
			return 0
		}
		// bandes vides au-dessus et au-dessous du texte
		h, b := part(cx-tx/2, cy-int(.62*r), cx+tx/2, cy-int(.3*r)), part(cx-tx/2, cy+int(.3*r), cx+tx/2, cy+int(.62*r))
		if h < 0 || b < 0 || h > .25 || b > .25 {
			return 0
		}
		// le texte occupe toute sa largeur
		for i := 0; i < 5; i++ {
			x := cx - tx + i*2*tx/5
			if part(x, cy-ty, x+2*tx/5, cy+ty+1) < .1 {
				return 0
			}
		}
		cercle, vide := 0, 0
		for a := 0; a < shakeAngles; a++ {
			if pres(cx+int(math.Round(r*cs[a])), cy+int(math.Round(r*sn[a]))) {
				cercle++
			}
			if a-cercle > shakeAngles/4 {
				return 0
			}
			if q := .86 * r; !pres(cx+int(math.Round(q*cs[a])), cy+int(math.Round(q*sn[a]))) {
				vide++
			}
		}
		if cercle < shakeAngles*cMin/100 || vide < shakeAngles*vMin/100 {
			return 0
		}
		return float64(cercle)*2 + float64(vide)
	}

	best, bx, by, br := 0.0, 0, 0, 0.0
	for r := float64(H) * shakeRMin; r <= float64(H)*shakeRMax; r += 1.5 {
		m := int(r) + 2
		for cy := m; cy < H-m; cy += 2 {
			for cx := m; cx < W-m; cx += 2 {
				if n := noter(cx, cy, r); n > best {
					best, bx, by, br = n, cx, cy, r
				}
			}
		}
	}
	if br == 0 {
		return 0, 0, false
	}
	return bx*k + k/2, by*k + k/2, true
}

// filtre remplace chaque pixel par le plus clair (ou le plus sombre) d'un carre de 5.
func filtre(src []byte, W, H int, clair bool) []byte {
	mieux := func(a, b byte) byte {
		if (a > b) == clair {
			return a
		}
		return b
	}
	tmp, out := make([]byte, len(src)), make([]byte, len(src))
	for y := 0; y < H; y++ {
		l := src[y*W : (y+1)*W]
		for x := range l {
			v := l[x]
			for d := 1; d <= 2; d++ {
				if x >= d {
					v = mieux(v, l[x-d])
				}
				if x+d < W {
					v = mieux(v, l[x+d])
				}
			}
			tmp[y*W+x] = v
		}
	}
	for y := 0; y < H; y++ {
		for x := 0; x < W; x++ {
			v := tmp[y*W+x]
			for d := 1; d <= 2; d++ {
				if y >= d {
					v = mieux(v, tmp[(y-d)*W+x])
				}
				if y+d < H {
					v = mieux(v, tmp[(y+d)*W+x])
				}
			}
			out[y*W+x] = v
		}
	}
	return out
}
