package main

import "testing"

func TestEcart(t *testing.T) {
	for texte, oui := range map[string]bool{
		"You just caught a Grandpa Horseshoe Crab at 12.4kg! (1/2500)":       true,
		"You just caught an Albino Grandpa Horseshoe Crab at 12kg! (1/2500)": true,
		"You just caugKta Grandpa Horsesh0e Cral) at 4.8kg! (1/2500)":        true,
		"Nou just caught a GrandpaHorseshoe Crabat 9kg!":                     true,
		"You just caught a Horseshoe Crab at 2kg! (1/20)":                    false,
		"You just caught a Giant Horseshoe Crab at 2kg! (1/20)":              false,
		"You just caught a Sandy Horseshoe Crab at 2kg! (1/20)":              false,
		"You just caught an Idol Slate Tuna at 37.9kg! (1/14)":               false,
		"You just caught a King Crab at 7kg! (1/90)":                         false,
		"Cliquez et maintenez n'importe où !":                                false,
		"":                                                                   false,
	} {
		if got := ecart(texte, poissonSuivi); (got <= 3) != oui {
			t.Errorf("%q : ecart %d", texte, got)
		}
	}
	for texte, oui := range map[string]bool{
		"Nou just caught an 'dm at 37.9kg! (1/14)":      true,
		"You just caugl\\ta Midnight Axolotl at 1.3kg!": true,
		"Cliquez et maintenez n'importe où !":           false,
		"+30% de vitesse de progression":                false,
	} {
		if got := ecart(texte, "just caught"); (got <= 3) != oui {
			t.Errorf("message %q : ecart %d", texte, got)
		}
	}
}

func TestSuivi(t *testing.T) {
	const crabe, autre = "You just caught a Grandpa Horseshoe Crab at 12kg!", "You just caught a Banditfish at 19.5kg!"
	type vue struct {
		texte    string
		remontee int64
	}
	rep := func(v vue, n int) (l []vue) {
		for ; n > 0; n-- {
			l = append(l, v)
		}
		return l
	}
	suite := func(l ...[]vue) (r []vue) {
		for _, x := range l {
			r = append(r, x...)
		}
		return r
	}
	for nom, c := range map[string]struct {
		vues []vue
		veut int
	}{
		"un message long":        {suite(rep(vue{"", 1}, 9), rep(vue{crabe, 1}, 12)), 1},
		"une lecture ratee":      {suite(rep(vue{"", 1}, 9), rep(vue{crabe, 1}, 3), rep(vue{"", 1}, 2), rep(vue{crabe, 1}, 3)), 1},
		"nom lisible apres coup": {suite(rep(vue{"", 1}, 9), rep(vue{"You just caught a Gr", 1}, 2), rep(vue{crabe, 1}, 3)), 1},
		"deux de suite":          {suite(rep(vue{"", 1}, 9), rep(vue{crabe, 1}, 5), rep(vue{crabe, 2}, 1), rep(vue{"", 2}, 3), rep(vue{crabe, 2}, 5)), 2},
		"remontee pas vue":       {suite(rep(vue{"", 1}, 9), rep(vue{crabe, 1}, 5), rep(vue{"", 1}, 8), rep(vue{crabe, 1}, 5)), 2},
		"autre poisson":          {suite(rep(vue{"", 1}, 9), rep(vue{autre, 1}, 5), rep(vue{"", 2}, 3), rep(vue{autre, 2}, 5)), 0},
	} {
		var s suivi
		n := 0
		for _, v := range c.vues {
			if s.voir(v.texte, v.remontee) {
				n++
			}
		}
		if n != c.veut {
			t.Errorf("%s : %d au lieu de %d", nom, n, c.veut)
		}
	}
}
