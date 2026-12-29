//go:build windows

package main

import (
	"strconv"
	"sync/atomic"
	"time"
)

// Modes choisis par l'utilisateur.
const (
	arret  = iota
	peche  // F6 : lance, shake, laisse remonter, relance
	secoue // F7 : shake seul, jusqu'a la remontee
	cages  // F4 : maintient E, lache, recommence
)

// Etapes de la prise en cours.
const (
	eRien = iota
	eLancer
	eShake
	eRemontee
	ePause
	eCage
)

const (
	toucheEntree = 0x1C
	// Touche de navigation de Roblox : BackSlash, reconnue par sa place sur le
	// clavier (a gauche d'Entree) et pas par son dessin. C'est * en AZERTY.
	toucheNav  = 0x2B
	toucheCage = 0x12 // E, a la meme place en AZERTY et en QWERTY

	delaiRetour = 5 * time.Second // sans geste ailleurs, on revient sur Roblox

	maintienMin, maintienMax = 1, 40 // duree du lancer, en dixiemes de seconde

	cageMin, cageMax = 1, 100 // duree d'appui pour une cage, en dixiemes de seconde
	// Entre deux cages : le jeu doit avoir retire celle qu'on vient de prendre, sinon
	// l'appui suivant porte encore sur elle et ne sert a rien.
	entreCages = 300 * time.Millisecond

	relanceMax = 100            // dix secondes
	uneSeule   = relanceMax + 1 // cran d'apres : ne pas relancer

	ignoreMax = 10 * time.Second // lancers ignores par le jeu avant d'arreter

	attenteMax = 2 * time.Minute // sans touche au bout de ce temps, on arrete
)

var (
	mode     atomic.Int32
	etape    atomic.Int32
	vitesse  atomic.Int32 // shakes par seconde
	maintien atomic.Int32 // duree d'appui du lancer, en dixiemes de seconde
	cage     atomic.Int32 // duree d'appui pour une cage, en dixiemes de seconde
	relance  atomic.Int32 // dixiemes de seconde entre une prise et le lancer suivant
	reste    atomic.Int64 // millisecondes avant le prochain lancer
	tenu     atomic.Int64 // debut de l'appui en cours (UnixMilli), 0 si relache
	tenue    atomic.Int32 // touche de l'appui en cours, 0 si c'est le clic
	compte   atomic.Int64 // lancers
	souris   atomic.Bool  // shake en cliquant sur le bouton, sinon au clavier
	retour   atomic.Bool  // revenir tout seul sur Roblox
	son      atomic.Bool  // sonner quand la remontee commence
	devant   atomic.Bool  // Roblox est la fenetre active
	bloque   atomic.Bool  // Windows semble refuser nos clics
	note     atomic.Value // pourquoi ca s'est arrete
)

func finir(raison string) {
	note.Store(raison)
	mode.Store(arret)
}

// boutons tient compte de l'option Windows "inverser les boutons de la souris".
func boutons() (bas, haut, vk uintptr) {
	if call(u32, "GetSystemMetrics", 23) != 0 {
		return 8, 0x10, 2
	}
	return 2, 4, 1
}

func enfonce(vk uintptr) bool { return call(u32, "GetAsyncKeyState", vk)&0x8000 != 0 }

func relacher() {
	if tenu.Swap(0) == 0 {
		return
	}
	if scan := uintptr(tenue.Swap(0)); scan != 0 {
		call(u32, "keybd_event", call(u32, "MapVirtualKeyW", scan, 3), scan, 2, 0)
		return
	}
	_, haut, _ := boutons()
	call(u32, "mouse_event", haut, 0, 0, 0, 0)
}

func touche(scan uintptr) {
	vk := call(u32, "MapVirtualKeyW", scan, 3)
	call(u32, "keybd_event", vk, scan, 0, 0)
	time.Sleep(25 * time.Millisecond)
	call(u32, "keybd_event", vk, scan, 2, 0)
}

var dernierRetour time.Time

// revenir remet Roblox devant quand le joueur ne touche plus a rien ailleurs.
// Rend false si le jeu est ferme.
func revenir() bool {
	if !retour.Load() || time.Since(dernierRetour) < 2*time.Second || repos() < delaiRetour {
		return true
	}
	dernierRetour = time.Now()
	return amenerRoblox()
}

func sonner() {
	if son.Load() {
		go func() {
			call(k32, "Beep", 660, 110)
			call(k32, "Beep", 990, 170)
		}()
	}
}

// attendre patiente d en restant pret a s'arreter. Tant que Roblox n'est pas
// devant, le temps ne compte pas. Rend false si le mode a change.
func attendre(m int32, d time.Duration) bool {
	const pas = 20 * time.Millisecond
	for {
		if mode.Load() != m {
			return false
		}
		ok := fenetreActive() != 0
		devant.Store(ok)
		if ok {
			if d <= 0 {
				return true
			}
			d -= pas
		} else if !revenir() {
			finir("Roblox a été fermé")
			return false
		}
		time.Sleep(pas)
	}
}

// Vus et modifies par la boucle seulement.
var (
	objets    []float32 // la barre d'objets quand elle est affichee
	objetsSur int32     // duree du lancer reussi pendant lequel elle s'est bien cachee, 0 si aucun
	pris      bool      // elle s'est cachee pendant ce lancer : le jeu l'a accepte
)

func verifierPris(h uintptr) {
	if !pris && ressemblance(objets, imageObjets(h)) < objetsCaches {
		pris = true
	}
}

// retenirObjets reprend l'image de reference, qui change avec le decor. Si elle n'a
// plus rien a voir, l'une des deux est mauvaise : on ne s'y fie plus pour l'instant.
func retenirObjets(h uintptr) {
	neuf := imageObjets(h)
	if ressemblance(objets, neuf) < objetsVisible {
		objetsSur = 0
	}
	objets = neuf
}

// lancerLigne maintient le clic puis le lache. Rend false si on a coupe ou si
// Roblox est passe derriere : le clic est alors lache tout de suite.
func lancerLigne(h uintptr) bool {
	bas, _, vk := boutons()
	if !placerSouris(h) {
		return false
	}
	pris = false
	if objets == nil {
		retenirObjets(h)
	}
	// aller-retour de 1 px : Roblox ignore parfois un clic sans mouvement
	call(u32, "mouse_event", 1, 1, 0, 0, 0)
	call(u32, "mouse_event", 1, 0xFFFFFFFF, 0, 0, 0)
	time.Sleep(20 * time.Millisecond)

	duree := time.Duration(maintien.Load()) * 100 * time.Millisecond
	debut, controle := time.Now(), false
	tenu.Store(debut.UnixMilli())
	call(u32, "mouse_event", bas, 0, 0, 0, 0)
	defer relacher()
	for {
		passe := time.Since(debut)
		if passe >= duree {
			return true
		}
		if mode.Load() != peche || fenetreActive() == 0 {
			return false
		}
		if !controle && passe > 150*time.Millisecond {
			controle = true
			bloque.Store(!enfonce(vk))
		}
		if duree-passe > 60*time.Millisecond {
			verifierPris(h)
		}
		p := duree - time.Since(debut)
		if p > 20*time.Millisecond {
			p = 20 * time.Millisecond
		}
		time.Sleep(p)
	}
}

func vueSure(m int32) bool { // deux images de suite, pour ecarter un hasard
	h := fenetreActive()
	return h != 0 && remonteeVisible(h) && attendre(m, 40*time.Millisecond) && remonteeVisible(h)
}

// secouer fait le shake jusqu'a ce que la remontee apparaisse. Rend false si on
// a coupe, si rien n'a mordu ou, en mode peche, s'il faut relancer la ligne.
func secouer(m int32) bool {
	const pas = 25 * time.Millisecond
	var total, depuisNav, depuisShake, depuisVue time.Duration
	var vu, clique point // dernier bouton apercu, dernier bouton clique
	var vuAvant bool
	depuisClic := time.Hour
	proche := func(a, b point) bool {
		dx, dy := a.x-b.x, a.y-b.y
		return dx*dx+dy*dy < 64
	}
	auClavier := !souris.Load()
	var g guet
	if auClavier {
		touche(toucheNav)
	}
	for {
		t := time.Now()
		if depuisVue >= 75*time.Millisecond {
			depuisVue = 0
			if vueSure(m) {
				g.signe()
				return true
			}
		}
		// au clavier on ne cherche pas les boutons : impossible de savoir
		if m == peche && !auClavier && g.perdue() {
			return false
		}
		if total > attenteMax {
			finir("Rien n'a mordu en 2 minutes")
			return false
		}
		if depuisShake >= time.Second/time.Duration(vitesse.Load()) {
			if auClavier {
				depuisShake = 0
				touche(toucheEntree)
			} else if h := fenetreActive(); h != 0 {
				// Un clic a cote annule la ligne : il faut voir le bouton deux fois au
				// meme endroit, et ne pas recliquer sur celui qui est en train de partir.
				p, ok := boutonShake(h)
				if ok {
					g.signe()
				}
				if ok && vuAvant && proche(p, vu) && (depuisClic > 600*time.Millisecond || !proche(p, clique)) &&
					mode.Load() == m && !remonteeVisible(h) && cliquerSur(h, p) {
					clique, depuisClic, depuisShake, ok = p, 0, 0, false
				}
				vu, vuAvant = p, ok
			}
		}
		if auClavier && depuisNav > 12*time.Second { // la navigation s'est peut-etre fermee
			depuisNav = 0
			touche(toucheNav)
		}
		d := time.Since(t) + pas
		if !attendre(m, pas) {
			return false
		}
		if time.Since(t) > 2*time.Second { // une pause hors de Roblox ne compte pas
			d = pas
			g.absence()
		}
		g.vide += d
		total, depuisNav, depuisShake, depuisVue, depuisClic = total+d, depuisNav+d, depuisShake+d, depuisVue+d, depuisClic+d
	}
}

var rates int // lancers de suite sans remontee (boucle seulement)

// uneBoucle suit une prise du lancer a la remontee.
func uneBoucle(m int32) {
	_, _, vk := boutons()
	if !attendre(m, 0) {
		return
	}
	if m == peche {
		// une remontee deja en cours, ou le joueur tient le clic : on ne touche a rien
		for vueSure(m) || enfonce(vk) {
			etape.Store(eRemontee)
			if !attendre(m, 100*time.Millisecond) {
				return
			}
		}
		for ignore := time.Duration(0); ; {
			etape.Store(eLancer)
			t := time.Now()
			if h := fenetreActive(); h != 0 && lancerLigne(h) {
				for i := 0; i < 5 && !pris; i++ { // un lancer court se voit un peu apres
					time.Sleep(20 * time.Millisecond)
					verifierPris(h)
				}
				if pris || objetsSur != maintien.Load() {
					break
				}
				if ignore += time.Since(t); ignore > ignoreMax {
					finir("Lancer ignoré : canne en main ?")
					return
				}
				if !attendre(m, 100*time.Millisecond) {
					return
				}
				continue
			}
			if !attendre(m, 300*time.Millisecond) {
				return
			}
		}
		compte.Add(1)
		etape.Store(eShake)
		if !attendre(m, 600*time.Millisecond) { // le bouchon tombe a l'eau
			return
		}
		if h := fenetreActive(); h != 0 && !remonteeVisible(h) {
			retenirObjets(h)
		}
		if !attendre(m, 300*time.Millisecond) {
			return
		}
	}

	etape.Store(eShake)
	if !secouer(m) {
		if rates++; rates >= ratesMax && mode.Load() == m {
			finir("Rien après " + strconv.Itoa(ratesMax) + " lancers : canne en main ?")
		}
		return
	}
	rates = 0
	if d := maintien.Load(); m == peche && pris && d >= 3 { // plus court, on peut la rater
		objetsSur = d
	}

	etape.Store(eRemontee)
	remontees.Add(1)
	sonner()
	if m == secoue {
		suiviFin.Store(time.Now().Add(2 * time.Minute).UnixMilli()) // le temps de remonter
		finir("La remontée a commencé, à toi")
		return
	}
	vue := time.Now() // derniere fois que la barre etait la
	for f := (finPrise{}); ; {
		if !attendre(m, 40*time.Millisecond) {
			return
		}
		h := fenetreActive()
		if h == 0 {
			continue
		}
		b := remonteeVisible(h)
		if b {
			vue = time.Now()
		}
		if f.finie(b, ressemblance(objets, imageObjets(h))) {
			break
		}
	}
	s := relance.Load()
	if s == uneSeule {
		finir("Prise terminée")
		return
	}
	etape.Store(ePause)
	for {
		r := time.Duration(s)*100*time.Millisecond - time.Since(vue)
		if r <= 0 {
			return
		}
		reste.Store(r.Milliseconds())
		if !attendre(m, min(r, 100*time.Millisecond)) {
			return
		}
	}
}

// uneCage maintient E le temps d'ouvrir une cage, puis lache pour passer a la suivante.
func uneCage() {
	if !attendre(cages, 0) {
		return
	}
	etape.Store(eCage)
	tenirTouche(toucheCage, time.Duration(cage.Load())*100*time.Millisecond)
	attendre(cages, entreCages)
}

// tenirTouche lache tout de suite si on coupe ou si Roblox passe derriere.
func tenirTouche(scan uintptr, duree time.Duration) {
	vk := call(u32, "MapVirtualKeyW", scan, 3)
	debut, controle := time.Now(), false
	tenue.Store(int32(scan))
	tenu.Store(debut.UnixMilli())
	call(u32, "keybd_event", vk, scan, 0, 0)
	defer relacher()
	for {
		passe := time.Since(debut)
		if passe >= duree || mode.Load() != cages || fenetreActive() == 0 {
			return
		}
		if !controle && passe > 150*time.Millisecond {
			controle = true
			bloque.Store(!enfonce(vk))
		}
		time.Sleep(min(duree-passe, 20*time.Millisecond))
	}
}

func boucle() {
	for {
		if m := mode.Load(); m == cages {
			uneCage()
			continue
		} else if m != arret {
			uneBoucle(m)
			continue
		}
		etape.Store(eRien)
		rates = 0
		time.Sleep(30 * time.Millisecond)
	}
}
