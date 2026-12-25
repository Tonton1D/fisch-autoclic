package main

import "math"

// Barre d'objets du bas, en fraction de la fenetre Roblox. Le jeu la cache pendant
// qu'on tient le lancer et pendant toute la remontee, puis la remontre des que le
// poisson est pris : c'est le signe le plus rapide de fin de prise.
const (
	objetsX0, objetsX1 = 0.30, 0.70
	objetsY0, objetsY1 = 0.93, 0.995

	objetsCaches  = 0.3 // ressemblance avec l'image de reference
	objetsVisible = 0.6

	absencesMax = 25 // vues sans barre de remontee, environ une seconde
)

// empreinte resume une image BGRA par ses contours, sur des blocs de k pixels.
func empreinte(pix []byte, larg, haut, k int) []float32 {
	if k < 1 || larg < 2*k || haut < 2*k || len(pix) < larg*haut*4 {
		return nil
	}
	W, H := larg/k, haut/k
	gris := make([]float32, W*H)
	for y := 0; y < H*k; y++ {
		for x := 0; x < W*k; x++ {
			i := (y*larg + x) * 4
			gris[y/k*W+x/k] += float32(int(pix[i]) + 2*int(pix[i+1]) + int(pix[i+2]))
		}
	}
	e := make([]float32, 0, 2*W*H)
	for y := 0; y < H; y++ {
		for x := 0; x < W; x++ {
			v := gris[y*W+x]
			if x+1 < W {
				e = append(e, gris[y*W+x+1]-v)
			}
			if y+1 < H {
				e = append(e, gris[(y+1)*W+x]-v)
			}
		}
	}
	return e
}

// ressemblance compare deux empreintes : 1 pour la meme image, vers 0 sinon.
func ressemblance(a, b []float32) float64 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	var ab, aa, bb float64
	for i := range a {
		x, y := float64(a[i]), float64(b[i])
		ab, aa, bb = ab+x*y, aa+x*x, bb+y*y
	}
	if aa == 0 || bb == 0 {
		return 0
	}
	return ab / math.Sqrt(aa*bb)
}

// finPrise suit la remontee jusqu'a sa fin.
type finPrise struct{ caches, revenus, absences int }

// finie recoit une vue de l'ecran. La barre de remontee disparait parfois un instant
// en pleine prise : sans la barre d'objets, il faut une seconde pour etre sur.
func (f *finPrise) finie(remontee bool, objets float64) bool {
	switch {
	case objets < objetsCaches:
		f.caches++
		f.revenus = 0
	case objets > objetsVisible && f.caches >= 3:
		f.revenus++
	default:
		f.revenus = 0
	}
	if remontee {
		f.absences = 0
		return false
	}
	f.absences++
	return f.revenus >= 2 || f.absences >= absencesMax
}
