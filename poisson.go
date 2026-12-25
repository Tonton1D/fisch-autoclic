package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
)

const poissonSuivi = "Grandpa Horseshoe Crab"

// Zone du message « You just caught a ... at 4kg! », en fraction de la fenetre Roblox.
const (
	messageX0, messageX1 = 0.20, 0.80
	messageY0, messageY1 = 0.75, 0.86
)

var (
	suiviPret atomic.Bool  // Windows sait lire du texte
	poissons  atomic.Int64 // total des prises du poisson suivi, garde sur le disque
	remontees atomic.Int64 // remontees commencees
	suiviFin  atomic.Int64 // UnixMilli : on lit encore l'ecran jusque-la apres l'arret
)

// lirePrises rend le nombre de prises par poisson, vide si le fichier manque ou est abime.
func lirePrises(fichier string) map[string]int64 {
	p := map[string]int64{}
	if b, err := os.ReadFile(fichier); err == nil && json.Unmarshal(b, &p) != nil || p == nil {
		p = map[string]int64{}
	}
	return p
}

// ajouterPrise compte une prise de plus, l'enregistre et rend le nouveau total. connu est
// le total deja affiche : il sert si le fichier a disparu ou n'a pas pu etre ecrit avant.
func ajouterPrise(fichier string, connu int64) int64 {
	p := lirePrises(fichier)
	n := max(p[poissonSuivi], connu) + 1
	p[poissonSuivi] = n
	b, _ := json.Marshal(p)
	os.MkdirAll(filepath.Dir(fichier), 0o755)
	// jamais de fichier a moitie ecrit : on ecrit a cote, puis on remplace
	for essai := 0; essai < 5 && !ecrire(fichier, b); essai++ {
		time.Sleep(50 * time.Millisecond) // un antivirus peut le tenir un instant
	}
	return n
}

func ecrire(fichier string, b []byte) bool {
	f, err := os.Create(fichier + ".new")
	if err != nil {
		return false
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	f.Close()
	return err == nil && os.Rename(fichier+".new", fichier) == nil
}

// ecart rend le nombre de fautes entre mot et le passage de texte qui lui ressemble
// le plus. Seules les lettres comptent.
func ecart(texte, mot string) int {
	lettres := func(s string) string {
		return strings.Map(func(r rune) rune {
			if r >= 'a' && r <= 'z' {
				return r
			}
			return -1
		}, strings.ToLower(s))
	}
	t, m := lettres(texte), lettres(mot)
	avant := make([]int, len(m)+1)
	for i := range avant {
		avant[i] = i
	}
	mieux := len(m)
	for j := 0; j < len(t); j++ {
		ligne := make([]int, len(m)+1)
		for i := 1; i <= len(m); i++ {
			faute := 1
			if m[i-1] == t[j] {
				faute = 0
			}
			ligne[i] = min(avant[i-1]+faute, avant[i]+1, ligne[i-1]+1)
		}
		avant = ligne
		mieux = min(mieux, ligne[len(m)])
	}
	return mieux
}

func estMessage(texte string) bool { return ecart(texte, "just caught") <= 3 }

func estPrise(texte string) bool { return estMessage(texte) && ecart(texte, poissonSuivi) <= 3 }

// suivi compte une seule fois chaque message, qui reste plusieurs secondes a l'ecran.
type suivi struct {
	compte   bool  // le message affiche a deja ete compte
	absences int   // lectures de suite sans message
	remontee int64 // derniere remontee connue
}

// voir recoit une lecture de l'ecran et dit s'il faut compter une prise.
func (s *suivi) voir(texte string, remontee int64) bool {
	if !estMessage(texte) {
		// une lecture ratee ne suffit pas : il faut une nouvelle remontee, ou deux secondes
		if s.absences++; s.absences >= 5 || remontee != s.remontee {
			s.compte, s.remontee = false, remontee
		}
		return false
	}
	s.absences = 0
	if s.compte || !estPrise(texte) {
		return false
	}
	s.compte = true
	return true
}

// enGris prepare une image BGRA pour la lecture de texte.
func enGris(pix []byte, larg, haut int) []byte {
	g := make([]byte, larg*haut)
	for i := range g {
		p := pix[i*4 : i*4+3]
		g[i] = byte((int(p[0]) + 2*int(p[1]) + int(p[2])) / 4)
	}
	return g
}

// enRelief est une autre preparation, meilleure sur un decor clair : elle garde ce qui
// depasse du plus sombre a r pixels a la ronde, donc le texte et son contour noir, et
// double la taille.
func enRelief(pix []byte, larg, haut, r int) []byte {
	clair := make([]byte, larg*haut)
	for i := range clair {
		p := pix[i*4 : i*4+3]
		clair[i] = max(p[0], p[1], p[2])
	}
	// le plus sombre d'un carre : par lignes, puis par colonnes
	lignes, relief := make([]byte, len(clair)), make([]byte, len(clair))
	for y := 0; y < haut; y++ {
		for x := 0; x < larg; x++ {
			m := byte(255)
			for i := max(x-r, 0); i <= min(x+r, larg-1); i++ {
				m = min(m, clair[y*larg+i])
			}
			lignes[y*larg+x] = m
		}
	}
	for y := 0; y < haut; y++ {
		for x := 0; x < larg; x++ {
			m := byte(255)
			for j := max(y-r, 0); j <= min(y+r, haut-1); j++ {
				m = min(m, lignes[j*larg+x])
			}
			relief[y*larg+x] = clair[y*larg+x] - m
		}
	}
	// chaque pixel double melange 9, 3, 3 et 1 parts des quatre plus proches
	g := make([]byte, 4*larg*haut)
	for y := 0; y < 2*haut; y++ {
		y0 := y / 2
		y1 := min(max(y0+y%2*2-1, 0), haut-1)
		for x := 0; x < 2*larg; x++ {
			x0 := x / 2
			x1 := min(max(x0+x%2*2-1, 0), larg-1)
			a, b := int(relief[y0*larg+x0]), int(relief[y0*larg+x1])
			c, d := int(relief[y1*larg+x0]), int(relief[y1*larg+x1])
			g[y*2*larg+x] = byte((9*a + 3*b + 3*c + d) / 16)
		}
	}
	return g
}

// lireMessage essaie les deux preparations et rend le meilleur texte. lire recoit une
// image en gris.
func lireMessage(pix []byte, larg, haut, r int, lire func(gris []byte, larg, haut int) string) string {
	if larg <= 0 || haut <= 0 || len(pix) < larg*haut*4 {
		return ""
	}
	a := lire(enGris(pix, larg, haut), larg, haut)
	if estPrise(a) {
		return a
	}
	if b := lire(enRelief(pix, larg, haut, r), 2*larg, 2*haut); estPrise(b) || !estMessage(a) {
		return b
	}
	return a
}
