package main

// Zone de l'ecran a regarder, en fraction de la fenetre Roblox : l'interieur du
// rail sombre de la remontee.
const (
	railX0, railX1 = 0.305, 0.695
	railY0, railY1 = 0.825, 0.88
)

// voitRemontee dit si l'image (BGRA, larg x haut, prise dans la zone ci-dessus)
// montre la barre de remontee : un segment blanc d'un seul tenant sur un rail sombre.
func voitRemontee(pix []byte, larg, haut int) bool {
	if larg < 40 || haut < 8 || len(pix) < larg*haut*4 {
		return false
	}
	trou := larg/40 + 1 // le trait du poisson coupe le segment blanc
	suite, best := 0, 0
	for y := 0; y < haut; y++ {
		blancs, sombres, premier, dernier, coupe := 0, 0, -1, -1, false
		for x := 0; x < larg; x++ {
			i := (y*larg + x) * 4
			b, g, r := pix[i], pix[i+1], pix[i+2]
			switch {
			case b > 210 && g > 210 && r > 210:
				if dernier >= 0 && x-dernier > trou {
					coupe = true
				}
				if premier < 0 {
					premier = x
				}
				dernier = x
				blancs++
			case b < 125 && g < 125 && r < 125:
				sombres++
			}
		}
		// le segment fait environ 30 % du rail avec une canne de base
		ok := !coupe && blancs > larg*5/100 && blancs < larg*85/100 && blancs+sombres > larg*90/100
		if ok {
			suite++
			if suite > best {
				best = suite
			}
		} else {
			suite = 0
		}
	}
	return best*100 >= haut*10 && best >= 3
}
