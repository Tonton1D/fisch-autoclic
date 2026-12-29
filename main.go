//go:build windows

// Fisch AutoClic : F6 peche (lancer, shake, relance), F7 shake seul, F4 cages a crabe,
// F8 quitter.
// N'envoie rien si Roblox n'est pas la fenetre active.
package main

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"
	"time"
	"unsafe"
)

const (
	larg, haut = 380, 774

	// Hauteurs dans la fenetre : les trois modes, les quatre curseurs, les quatre options.
	yModes, pasModes       = 182, 64
	yCurseurs, pasCurseurs = 376, 48
	yOptions, pasOptions   = 580, 33
	yPied                  = 717

	ciel   = 0xFFF6DDB5
	encre  = 0xFF12343C
	encre2 = 0xFF4A5A55
	eau    = 0xFF1D6570
	fond   = 0xFF123F49
	carte  = 0xFF1B525D
	survol = 0xFF22606C
	creux  = 0xFF0C2E36
	ecume  = 0xFFF1F6F2
	brume  = 0xFFA9C9C8
	rouge  = 0xFFE8472F
)

var (
	win        uintptr
	echelle    float32     = 1
	surf       int         // zone sous la souris
	glisse     int         // curseur en cours de deplacement
	choisi     = zMaintien // curseur regle par les fleches
	topmost    = true
	anime      = true
	debut      = time.Now()
	touches    string // touches deja prises
	apresMaj   = len(os.Args) > 1 && os.Args[1] == "--maj"
	redemarrer bool
)

const (
	zRien = iota
	zLancer
	zShake
	zCages
	zMaintien
	zRelance
	zVitesse
	zCage
	zSouris
	zRetour
	zSon
	zDevant
	zMaj
)

type reglages struct {
	Vitesse, Maintien, Relance, Cage int32
	Souris, Retour, Son, Devant      bool
	Pause                            int32 `json:",omitempty"` // avant la 1.4.5 : en secondes, 0 = une seule prise
}

func fichierReglages() string {
	d, _ := os.UserConfigDir()
	return filepath.Join(d, "FischAutoClic", "reglages.json")
}

func fichierPoissons() string {
	return filepath.Join(filepath.Dir(fichierReglages()), "poissons.json")
}

func charger() {
	r := reglages{Vitesse: 10, Maintien: 20, Relance: -1, Cage: 20, Souris: true, Retour: true, Son: true, Devant: true, Pause: 3}
	if b, err := os.ReadFile(fichierReglages()); err == nil {
		json.Unmarshal(b, &r)
	}
	vitesse.Store(borner(r.Vitesse, 1, 20))
	maintien.Store(borner(r.Maintien, maintienMin, maintienMax))
	cage.Store(borner(r.Cage, cageMin, cageMax))
	if r.Relance < 0 {
		if r.Relance = borner(r.Pause*10, 0, relanceMax); r.Pause == 0 {
			r.Relance = uneSeule
		}
	}
	relance.Store(borner(r.Relance, 0, uneSeule))
	souris.Store(r.Souris)
	retour.Store(r.Retour)
	son.Store(r.Son)
	topmost = r.Devant
	poissons.Store(max(lirePrises(fichierPoissons())[poissonSuivi], 0))
}

func sauver() {
	b, _ := json.Marshal(reglages{Vitesse: vitesse.Load(), Maintien: maintien.Load(), Relance: relance.Load(), Cage: cage.Load(),
		Souris: souris.Load(), Retour: retour.Load(), Son: son.Load(), Devant: topmost})
	os.MkdirAll(filepath.Dir(fichierReglages()), 0o755)
	os.WriteFile(fichierReglages(), b, 0o644)
}

func zone(x, y float32) int {
	in := func(a, b, c, d float32) bool { return x >= a && x < c && y >= b && y < d }
	for i, z := range []int{zLancer, zShake, zCages} {
		if h := float32(yModes + i*pasModes); in(20, h, 360, h+56) {
			return z
		}
	}
	for i, z := range []int{zMaintien, zRelance, zVitesse, zCage} {
		if h := float32(yCurseurs + i*pasCurseurs); in(12, h+22, 368, h+50) {
			return z
		}
	}
	for i, z := range []int{zSouris, zRetour, zSon, zDevant} {
		if h := float32(yOptions + i*pasOptions); in(20, h-4, 360, h-4+pasOptions) {
			return z
		}
	}
	if in(20, yPied+8, 270, yPied+40) {
		return zMaj
	}
	return zRien
}

func milliers(n int64) string {
	s := strconv.FormatInt(n, 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "\u00a0" + s[i:]
	}
	return s
}

func (t toile) inter(on bool, x, y float32) {
	if on {
		t.boite(rouge, x, y, 44, 24, 12)
		t.rond(ecume, x+32, y+12, 9)
	} else {
		t.boite(creux, x, y, 44, 24, 12)
		t.rond(brume, x+12, y+12, 9)
	}
}

func (t toile) ligne(z int, touche, titre, sous string, on bool, y float32) {
	c := uint32(carte)
	if surf == z {
		c = survol
	}
	t.boite(c, 20, y, 340, 56, 10)
	t.boite(creux, 34, y+12, 36, 32, 6)
	t.texte(touche, ecume, 15, true, 34, y+12, 36, 32, centre)
	t.texte(titre, ecume, 16, true, 82, y+6, 210, 24, gauche)
	t.texte(sous, brume, 12.5, false, 82, y+29, 215, 20, gauche)
	t.inter(on, 302, y+16)
}

func borner(v, a, b int32) int32 {
	if v < a {
		return a
	}
	if v > b {
		return b
	}
	return v
}

func secondes(dixiemes int32) string {
	return strconv.Itoa(int(dixiemes/10)) + "," + strconv.Itoa(int(dixiemes%10)) + " s"
}

// part : position 0..1 du curseur.
func (t toile) curseur(nom, valeur string, part, y float32) {
	t.texte(nom, ecume, 14, false, 20, y, 180, 22, gauche)
	t.texte(valeur, ecume, 14, true, 200, y, 160, 22, droite)
	px := 28 + part*324
	t.boite(creux, 20, y+33, 340, 8, 4)
	t.boite(brume, 20, y+33, px-16, 8, 4)
	t.rond(ecume, px, y+37, 9)
}

func dessiner(t toile) {
	m := mode.Load()
	marche := m != arret && devant.Load()
	s := float64(0)
	if anime && marche {
		s = time.Since(debut).Seconds()
	}
	vague := func(x float64) float32 {
		return float32(150 + 3*math.Sin(x/34+s*2.2) + 1.5*math.Sin(x/15-s*3))
	}

	// ciel, puis tout le reste de la fenetre est sous l'eau
	t.rect(ciel, 0, 0, larg, haut)
	surface := func(c uint32, dy float32) {
		pts := []float32{0, haut}
		for x := 0; x <= larg; x += 5 {
			pts = append(pts, float32(x), vague(float64(x))+dy)
		}
		t.polygone(c, append(pts, larg, haut))
	}

	const bx = 318
	by := vague(bx) - 2
	appui := int32(0) // dixiemes de seconde deja maintenus
	if d := tenu.Load(); d != 0 {
		plein := maintien.Load()
		if m == cages {
			plein = cage.Load()
		}
		appui = borner(int32((time.Now().UnixMilli()-d)/100), 0, plein)
		by -= 60 * float32(appui) / float32(plein) // le bouchon sort de l'eau, pret a partir
	} else if marche {
		by += float32(4 * math.Abs(math.Sin(s*5)))
	}
	t.courbe(encre, 1.3, []float32{bx, by - 31, 312, by - 85, 340, 30, larg, 8})
	t.rect(encre, bx-1.5, by-31, 3, 14)
	t.rond(ecume, bx, by, 18)
	t.demi(rouge, bx, by, 18, 180, 180)
	t.rect(encre, bx-18, by-1.5, 36, 3)
	surface(eau, 3)
	surface(fond, 14)

	nom, sous := "Arrêté", "Canne en main, puis F6"
	if n, _ := note.Load().(string); n != "" {
		sous = n
	}
	if m == peche {
		nom = "Pêche"
	} else if m == secoue {
		nom = "Shake"
	} else if m == cages {
		nom = "Cages à crabe"
	}
	if m != arret {
		sous = "En pause : reviens dans Roblox"
		if retour.Load() {
			if r := delaiRetour - repos(); r > 0 {
				sous = "Retour sur Roblox dans " + strconv.Itoa(int(r/time.Second)+1) + " s"
			} else {
				sous = "Retour sur Roblox…"
			}
		}
		if marche {
			switch etape.Load() {
			case eCage:
				sous = "Maintien de la touche E : " + secondes(appui)
			case eLancer:
				sous = "Maintien du clic : " + secondes(appui)
			case eShake:
				sous = "Ligne à l'eau, shake en cours"
			case eRemontee:
				sous = "À toi : remonte le poisson !"
			case ePause:
				sous = "Nouveau lancer dans " + strconv.FormatInt((reste.Load()+999)/1000, 10) + " s"
			}
		}
	}
	t.texte(nom, encre, 32, true, 20, 24, 270, 42, gauche)
	t.texte(sous, encre2, 14, false, 20, 66, 270, 22, gauche)
	if n, p := compte.Load(), poissons.Load(); n > 0 || p > 0 {
		bilan := milliers(n) + map[bool]string{true: " lancer", false: " lancers"}[n <= 1]
		if p > 0 || suiviPret.Load() {
			bilan += "  ·  " + milliers(p) + " " + poissonSuivi
		} else {
			bilan += " depuis l'ouverture"
		}
		t.texte(bilan, encre2, 12.5, false, 20, 90, 270, 20, gauche)
	}

	t.ligne(zLancer, "F6", "Pêche", "Lance, shake, et relance", m == peche, yModes)
	t.ligne(zShake, "F7", "Shake seul", "Tu lances, il fait le shake", m == secoue, yModes+pasModes)
	t.ligne(zCages, "F4", "Cages à crabe", "Maintient E, lâche, recommence", m == cages, yModes+2*pasModes)

	mt, rl, v, cg := maintien.Load(), relance.Load(), vitesse.Load(), cage.Load()
	t.curseur("Maintien du lancer", secondes(mt), float32(mt-maintienMin)/(maintienMax-maintienMin), yCurseurs)
	val := secondes(rl) + " après la prise"
	if rl == 0 {
		val = "Direct"
	} else if rl == uneSeule {
		val = "Une seule prise"
	}
	t.curseur("Relancer", val, float32(rl)/uneSeule, yCurseurs+pasCurseurs)
	t.curseur("Vitesse du shake", strconv.Itoa(int(v))+" par seconde", float32(v-1)/19, yCurseurs+2*pasCurseurs)
	t.curseur("Maintien pour une cage", secondes(cg), float32(cg-cageMin)/(cageMax-cageMin), yCurseurs+3*pasCurseurs)

	for i, o := range []struct {
		nom string
		on  bool
	}{
		{"Shake à la souris (sans touche)", souris.Load()},
		{"Revenir seul sur Roblox", retour.Load()},
		{"Son quand ça mord", son.Load()},
		{"Garder la fenêtre devant le jeu", topmost},
	} {
		y := float32(yOptions + i*pasOptions)
		t.texte(o.nom, ecume, 14, false, 20, y, 270, 24, gauche)
		t.inter(o.on, 316, y)
	}

	t.rect(carte, 20, yPied, 340, 1)
	bas, _ := etatMaj.Load().(string)
	if touches != "" {
		bas = touches + " déjà prise par un autre logiciel"
	}
	if bloque.Load() {
		t.boite(rouge, 20, yPied+10, 250, 30, 8)
		t.texte("Clics bloqués ? Ouvrir en admin", ecume, 13, true, 20, yPied+10, 250, 30, centre)
	} else if majPrete.Load() {
		t.boite(rouge, 20, yPied+10, 250, 30, 8)
		t.texte(bas, ecume, 13, true, 20, yPied+10, 250, 30, centre)
	} else {
		c := uint32(brume)
		if surf == zMaj {
			c = ecume
		}
		t.texte("v"+Version+"  ·  "+bas, c, 12.5, false, 20, yPied+13, 265, 24, gauche)
	}
	t.texte("F8 quitter", brume, 12.5, false, 280, yPied+13, 80, 24, droite)
}

func peindre(h uintptr) {
	var ps paintStruct
	dc := call(u32, "BeginPaint", h, uintptr(unsafe.Pointer(&ps)))
	l, ht := uintptr(math.Round(float64(larg*echelle))), uintptr(math.Round(float64(haut*echelle)))
	mem := call(g32, "CreateCompatibleDC", dc)
	bmp := call(g32, "CreateCompatibleBitmap", dc, l, ht)
	old := call(g32, "SelectObject", mem, bmp)
	var t toile
	call(gdp, "GdipCreateFromHDC", mem, uintptr(unsafe.Pointer(&t.g)))
	call(gdp, "GdipSetSmoothingMode", t.g, 4)
	call(gdp, "GdipSetTextRenderingHint", t.g, 4)
	call(gdp, "GdipScaleWorldTransform", t.g, f(echelle), f(echelle), 0)
	dessiner(t)
	call(gdp, "GdipDeleteGraphics", t.g)
	call(g32, "BitBlt", dc, 0, 0, l, ht, mem, 0, 0, 0x00CC0020)
	call(g32, "SelectObject", mem, old)
	call(g32, "DeleteObject", bmp)
	call(g32, "DeleteDC", mem)
	call(u32, "EndPaint", h, uintptr(unsafe.Pointer(&ps)))
}

func rafraichir() { call(u32, "InvalidateRect", win, 0, 0) }

func basculer(m int32) {
	if mode.Load() == m {
		m = arret
	}
	note.Store("")
	mode.Store(m)
	if m != arret && !amenerRoblox() {
		finir("Roblox n'est pas ouvert")
	}
	rafraichir()
}

func poserDevant() {
	pos := ^uintptr(1) // HWND_NOTOPMOST
	if topmost {
		pos = ^uintptr(0)
	}
	call(u32, "SetWindowPos", win, pos, 0, 0, 0, 0, 0x13)
}

func glisser(x float32) {
	p := math.Max(0, math.Min(1, float64((x-28)/324)))
	switch glisse {
	case zMaintien:
		maintien.Store(maintienMin + int32(math.Round(p*(maintienMax-maintienMin))))
	case zRelance:
		relance.Store(int32(math.Round(p * uneSeule)))
	case zVitesse:
		vitesse.Store(1 + int32(math.Round(p*19)))
	case zCage:
		cage.Store(cageMin + int32(math.Round(p*(cageMax-cageMin))))
	}
	rafraichir()
}

func decaler(d int32) {
	switch choisi {
	case zMaintien:
		maintien.Store(borner(maintien.Load()+d, maintienMin, maintienMax))
	case zRelance:
		relance.Store(borner(relance.Load()+d, 0, uneSeule))
	case zVitesse:
		vitesse.Store(borner(vitesse.Load()+d, 1, 20))
	case zCage:
		cage.Store(borner(cage.Load()+d, cageMin, cageMax))
	}
	sauver()
	rafraichir()
}

var dernier string

func proc(h, m, wp, lp uintptr) uintptr {
	x := float32(int16(lp)) / echelle
	y := float32(int16(lp>>16)) / echelle
	switch uint32(m) {
	case 0x000F: // WM_PAINT
		peindre(h)
		return 0
	case 0x0014: // WM_ERASEBKGND
		return 1
	case 0x0113: // WM_TIMER
		if wp == 2 { // recherche periodique
			go verifierMaj()
			return 0
		}
		if call(u32, "IsIconic", h) != 0 {
			return 0
		}
		bas, _ := etatMaj.Load().(string)
		etat := strconv.Itoa(int(mode.Load())) + strconv.FormatBool(devant.Load() && mode.Load() != arret) + strconv.FormatBool(bloque.Load()) + milliers(poissons.Load()) + bas
		if etat != dernier || mode.Load() != arret {
			dernier = etat
			rafraichir()
		}
		// mise a jour trouvee au lancement et rien en cours : on redemarre tout seul
		if majPrete.Load() && mode.Load() == arret && time.Since(debut) < 20*time.Second && !redemarrer {
			redemarrer = true
			call(u32, "PostQuitMessage", 0)
		}
		return 0
	case 0x0312: // WM_HOTKEY
		switch wp {
		case 1:
			basculer(peche)
		case 2:
			basculer(secoue)
		case 3:
			call(u32, "PostQuitMessage", 0)
		case 4:
			basculer(cages)
		}
		return 0
	case 0x0200: // WM_MOUSEMOVE
		if glisse != zRien {
			glisser(x)
			return 0
		}
		if z := zone(x, y); z != surf {
			surf = z
			t := struct {
				n, fl uint32
				h     uintptr
				d     uint32
			}{fl: 2, h: h}
			t.n = uint32(unsafe.Sizeof(t))
			call(u32, "TrackMouseEvent", uintptr(unsafe.Pointer(&t)))
			rafraichir()
		}
		return 0
	case 0x02A3: // WM_MOUSELEAVE
		surf = zRien
		rafraichir()
		return 0
	case 0x0020: // WM_SETCURSOR
		if lp&0xFFFF == 1 && surf != zRien {
			call(u32, "SetCursor", call(u32, "LoadCursorW", 0, 32649))
			return 1
		}
	case 0x0201: // WM_LBUTTONDOWN
		switch z := zone(x, y); z {
		case zLancer:
			basculer(peche)
		case zShake:
			basculer(secoue)
		case zCages:
			basculer(cages)
		case zMaintien, zRelance, zVitesse, zCage:
			glisse, choisi = z, z
			call(u32, "SetCapture", h)
			glisser(x)
		case zSouris:
			souris.Store(!souris.Load())
			sauver()
			rafraichir()
		case zRetour:
			retour.Store(!retour.Load())
			sauver()
			rafraichir()
		case zSon:
			son.Store(!son.Load())
			sonner()
			sauver()
			rafraichir()
		case zDevant:
			topmost = !topmost
			poserDevant()
			sauver()
			rafraichir()
		case zMaj:
			if bloque.Load() {
				mode.Store(arret)
				if call(s32, "ShellExecuteW", 0, uintptr(w("runas")), uintptr(w(chemin)), uintptr(w("--admin")), 0, 1) > 32 {
					call(u32, "PostQuitMessage", 0)
				}
			} else if majPrete.Load() {
				redemarrer = true
				call(u32, "PostQuitMessage", 0)
			} else {
				go verifierMaj()
			}
		}
		return 0
	case 0x0202: // WM_LBUTTONUP
		if glisse != zRien {
			glisse = zRien
			call(u32, "ReleaseCapture")
			sauver()
		}
		return 0
	case 0x0100: // WM_KEYDOWN
		if wp == 0x25 || wp == 0x27 { // fleches gauche / droite
			decaler(int32(wp) - 0x26)
			return 0
		}
	case 0x0002: // WM_DESTROY
		call(u32, "PostQuitMessage", 0)
		return 0
	}
	return call(u32, "DefWindowProcW", h, m, wp, lp)
}

func main() {
	runtime.LockOSThread()
	charger()
	etatMaj.Store("")
	note.Store("")
	gdiStart()
	if d := call(u32, "GetDpiForSystem"); d > 0 {
		echelle = float32(d) / 96
	}
	var bureau rect // la fenetre doit tenir entiere au-dessus de la barre des taches
	call(u32, "SystemParametersInfoW", 0x30, 0, uintptr(unsafe.Pointer(&bureau)), 0)
	if place := float32(bureau.b-bureau.t) - 50; place > 300 && place < haut*echelle {
		echelle = place / haut
	}
	var anim int32 = 1
	call(u32, "SystemParametersInfoW", 0x1042, 0, uintptr(unsafe.Pointer(&anim)), 0)
	anime = anim != 0

	inst := call(k32, "GetModuleHandleW", 0)
	icone := call(u32, "LoadIconW", inst, 1)
	classe := w("FischAutoClic")
	cls := wndClass{proc: syscall.NewCallback(proc), inst: inst, icon: icone, iconSm: icone,
		cursor: call(u32, "LoadCursorW", 0, 32512), name: uintptr(classe)}
	cls.size = uint32(unsafe.Sizeof(cls))
	call(u32, "RegisterClassExW", uintptr(unsafe.Pointer(&cls)))
	runtime.KeepAlive(classe)
	r := rect{0, 0, int32(math.Round(float64(larg * echelle))), int32(math.Round(float64(haut * echelle)))}
	const style = 0x00CA0000
	call(u32, "AdjustWindowRectEx", uintptr(unsafe.Pointer(&r)), style, 0, 0)
	win = call(u32, "CreateWindowExW", 0, uintptr(w("FischAutoClic")), uintptr(w("Fisch AutoClic")), style,
		20, uintptr(bureau.t)+8, uintptr(r.r-r.l), uintptr(r.b-r.t), 0, 0, inst, 0)
	if win == 0 {
		call(u32, "MessageBoxW", 0, uintptr(w("Impossible d'ouvrir la fenêtre.")), uintptr(w("Fisch AutoClic")), 0x10)
		return
	}
	barre, texteBarre := uint32(0xB5DDF6), uint32(0x3C3412) // BGR : la barre prolonge le ciel (Windows 11)
	call(dwm, "DwmSetWindowAttribute", win, 35, uintptr(unsafe.Pointer(&barre)), 4)
	call(dwm, "DwmSetWindowAttribute", win, 36, uintptr(unsafe.Pointer(&texteBarre)), 4)
	poserDevant()
	call(u32, "ShowWindow", win, 5)

	for i, n := range []uintptr{6, 7, 8, 4} { // touches F
		ok := false
		for essai := 0; essai < 6 && !ok; essai++ { // l'ancienne version peut finir de se fermer
			if ok = call(u32, "RegisterHotKey", win, uintptr(i+1), 0x4000, 0x6F+n) != 0; !ok && len(os.Args) > 1 {
				time.Sleep(300 * time.Millisecond)
			}
		}
		if !ok && touches == "" {
			touches = "F" + strconv.Itoa(int(n))
		}
	}
	call(u32, "SetTimer", win, 1, 50, 0)
	call(u32, "SetTimer", win, 2, 3*3600*1000, 0)
	go boucle()
	go suivre()
	go nettoyer()
	if apresMaj { // evite toute boucle de redemarrage
		etatMaj.Store("Mise à jour installée")
	} else {
		go verifierMaj()
	}

	var m msgT
	for int32(call(u32, "GetMessageW", uintptr(unsafe.Pointer(&m)), 0, 0, 0)) > 0 {
		call(u32, "TranslateMessage", uintptr(unsafe.Pointer(&m)))
		call(u32, "DispatchMessageW", uintptr(unsafe.Pointer(&m)))
	}
	mode.Store(arret)
	time.Sleep(60 * time.Millisecond) // la boucle voit l'arret et lache elle-meme
	relacher()                        // ne jamais quitter en laissant le clic ou la touche enfonces
	if redemarrer {
		relancer()
	}
}
