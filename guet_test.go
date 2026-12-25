package main

import (
	"testing"
	"time"
)

// attend rend le temps sans signe au bout duquel le guet demande de relancer.
func attend(g guet) time.Duration {
	for g.vide = 0; !g.perdue(); g.vide += 100 * time.Millisecond {
		if g.vide > time.Minute {
			return 0
		}
	}
	return g.vide.Round(time.Second)
}

func TestGuet(t *testing.T) {
	defer func() { habituel = 0 }()
	for _, c := range []struct {
		nom      string
		habituel time.Duration
		vu       bool
		veut     time.Duration
	}{
		{"canne inconnue", 0, false, 15 * time.Second},
		{"canne rapide", 300 * time.Millisecond, false, 5 * time.Second},
		{"canne moyenne", 2 * time.Second, false, 8 * time.Second},
		{"canne lente", 10 * time.Second, false, 15 * time.Second},
		{"shake deja vu", 300 * time.Millisecond, true, 15 * time.Second},
	} {
		habituel = c.habituel
		if got := attend(guet{vu: c.vu}); got != c.veut {
			t.Errorf("%s : relance apres %v au lieu de %v", c.nom, got, c.veut)
		}
	}
}

func TestGuetApprend(t *testing.T) {
	defer func() { habituel = 0 }()
	habituel = 0
	g := guet{vide: 2 * time.Second}
	g.signe()
	g.vide = 9 * time.Second // entre deux boutons : ne dit rien sur la canne
	g.signe()
	if habituel != 2*time.Second || g.vide != 0 || !g.vu {
		t.Errorf("habituel %v, %+v", habituel, g)
	}
	g.vide = 3 * time.Second
	g.absence()
	if g.vide != 0 || g.vu {
		t.Errorf("apres une absence : %+v", g)
	}
}
