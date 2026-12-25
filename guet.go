package main

import "time"

const (
	signeMin = 5 * time.Second
	signeMax = 15 * time.Second

	ratesMax = 5 // lancers de suite sans rien avant d'arreter
)

// guet dit quand la ligne n'est sans doute plus a l'eau : lancer ignore par le jeu,
// ou poisson remonte pendant que Roblox etait derriere une autre fenetre. Un signe
// est un bouton SHAKE ou la barre de remontee.
type guet struct {
	vide time.Duration // temps passe sans signe
	vu   bool          // un signe depuis le lancer
}

// habituel : le plus long temps vu entre un lancer et le premier signe. Il depend de
// la canne : une canne rapide permet de relancer plus tot.
var habituel time.Duration

func (g *guet) signe() {
	if !g.vu && g.vide > habituel {
		habituel = g.vide
	}
	g.vide, g.vu = 0, true
}

// absence : Roblox est passe derriere, on ne sait plus ou en est la ligne.
func (g *guet) absence() { g.vide, g.vu = 0, false }

func (g *guet) perdue() bool {
	limite := signeMax
	if !g.vu && habituel > 0 {
		limite = min(max(4*habituel, signeMin), signeMax)
	}
	return g.vide > limite
}
