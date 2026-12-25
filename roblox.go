//go:build windows

package main

import (
	"strings"
	"syscall"
	"time"
	"unsafe"
)

type point struct{ x, y int32 }

func (p point) val() uintptr { return uintptr(uint32(p.x)) | uintptr(uint32(p.y))<<32 }

// nomExe rend le nom du programme d'un processus. Le deuxieme essai ne demande
// aucun acces au processus : il marche meme si Roblox refuse qu'on l'ouvre.
func nomExe(pid uint32) string {
	if ph := call(k32, "OpenProcess", 0x1000, 0, uintptr(pid)); ph != 0 {
		defer call(k32, "CloseHandle", ph)
		buf := make([]uint16, 1024)
		n := uint32(len(buf))
		if call(k32, "QueryFullProcessImageNameW", ph, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n))) != 0 {
			s := strings.ToLower(syscall.UTF16ToString(buf[:n]))
			return s[strings.LastIndex(s, "\\")+1:]
		}
	}
	var e struct {
		size, usage, pid uint32
		heap             uintptr
		mod, th, parent  uint32
		pri              int32
		flags            uint32
		exe              [260]uint16
	}
	e.size = uint32(unsafe.Sizeof(e))
	s := call(k32, "CreateToolhelp32Snapshot", 2, 0)
	if s == ^uintptr(0) || s == 0 {
		return ""
	}
	defer call(k32, "CloseHandle", s)
	for ok := call(k32, "Process32FirstW", s, uintptr(unsafe.Pointer(&e))); ok != 0; ok = call(k32, "Process32NextW", s, uintptr(unsafe.Pointer(&e))) {
		if e.pid == pid {
			return strings.ToLower(syscall.UTF16ToString(e.exe[:]))
		}
	}
	return ""
}

func titre(h uintptr) string {
	t := make([]uint16, 256)
	call(u32, "GetWindowTextW", h, uintptr(unsafe.Pointer(&t[0])), 256)
	return syscall.UTF16ToString(t)
}

func estRoblox(h uintptr) bool {
	if h == 0 {
		return false
	}
	var pid uint32
	call(u32, "GetWindowThreadProcessId", h, uintptr(unsafe.Pointer(&pid)))
	switch nomExe(pid) {
	case "robloxplayerbeta.exe", "windows10universal.exe":
		return true
	case "applicationframehost.exe": // version Microsoft Store
		return titre(h) == "Roblox"
	}
	return false
}

var dernierH uintptr // evite de reinterroger Windows a chaque tour (boucle seulement)

// fenetreActive rend la fenetre Roblox si elle est devant, sinon 0.
func fenetreActive() uintptr {
	h := call(u32, "GetForegroundWindow")
	if h != 0 && h == dernierH {
		return h
	}
	if !estRoblox(h) {
		return 0
	}
	dernierH = h
	return h
}

// zoneJeu rend l'interieur de la fenetre, en coordonnees ecran.
func zoneJeu(h uintptr) (o point, l, ht int32) {
	var r rect
	call(u32, "GetClientRect", h, uintptr(unsafe.Pointer(&r)))
	call(u32, "ClientToScreen", h, uintptr(unsafe.Pointer(&o)))
	return o, r.r, r.b
}

// chercherRoblox rend la fenetre du jeu, 0 s'il n'est pas ouvert.
func chercherRoblox() uintptr {
	h := call(u32, "GetTopWindow", 0)
	for i := 0; h != 0 && i < 5000; i++ {
		if call(u32, "IsWindowVisible", h) != 0 && titre(h) != "" && estRoblox(h) {
			return h
		}
		h = call(u32, "GetWindow", h, 2)
	}
	return 0
}

// amenerRoblox passe Roblox au premier plan. Rend false s'il n'est pas ouvert.
func amenerRoblox() bool {
	if estRoblox(call(u32, "GetForegroundWindow")) {
		return true
	}
	h := chercherRoblox()
	if h == 0 {
		return false
	}
	if call(u32, "IsIconic", h) != 0 {
		call(u32, "ShowWindow", h, 9)
	}
	// Windows ne laisse passer devant que le programme qui a envoye la derniere
	// entree : un mouvement de souris nul suffit.
	call(u32, "mouse_event", 1, 0, 0, 0, 0)
	call(u32, "SetForegroundWindow", h)
	return true
}

// repos rend le temps ecoule depuis le dernier geste a la souris ou au clavier.
func repos() time.Duration {
	i := struct{ taille, quand uint32 }{taille: 8}
	call(u32, "GetLastInputInfo", uintptr(unsafe.Pointer(&i)))
	return time.Duration(uint32(call(k32, "GetTickCount"))-i.quand) * time.Millisecond
}

func sourisDansJeu(h uintptr) bool {
	var p point
	call(u32, "GetCursorPos", uintptr(unsafe.Pointer(&p)))
	o, l, ht := zoneJeu(h)
	return p.x >= o.x && p.y >= o.y && p.x < o.x+l && p.y < o.y+ht && dessous(p) == h
}

func dessous(p point) uintptr {
	return call(u32, "GetAncestor", call(u32, "WindowFromPoint", p.val()), 2)
}

// placerSouris met la souris dans le jeu si elle est ailleurs, par exemple sur
// notre fenetre, et verifie qu'elle y reste. Rend false sinon : il ne faut alors
// pas cliquer, le clic partirait au mauvais endroit.
func placerSouris(h uintptr) bool {
	for essai := 0; essai < 10; essai++ {
		if sourisDansJeu(h) {
			time.Sleep(60 * time.Millisecond)
			if sourisDansJeu(h) {
				return true
			}
		}
		o, l, ht := zoneJeu(h)
		for _, c := range [][2]int32{{50, 40}, {75, 40}, {25, 40}, {50, 65}, {75, 65}} {
			q := point{o.x + l*c[0]/100, o.y + ht*c[1]/100}
			if dessous(q) == h {
				call(u32, "SetCursorPos", uintptr(q.x), uintptr(q.y))
				break
			}
		}
		time.Sleep(60 * time.Millisecond)
	}
	return false
}

// capturer copie un morceau de l'ecran, en BGRA.
func capturer(x, y, l, ht int32) []byte {
	if l <= 0 || ht <= 0 {
		return nil
	}
	pix := make([]byte, int(l)*int(ht)*4)
	bi := struct {
		size           uint32
		w, h           int32
		plans, bits    uint16
		comp, img      uint32
		xp, yp         int32
		used, imp, pad uint32
	}{size: 40, w: l, h: -ht, plans: 1, bits: 32}
	ecran := call(u32, "GetDC", 0)
	mem := call(g32, "CreateCompatibleDC", ecran)
	bmp := call(g32, "CreateCompatibleBitmap", ecran, uintptr(l), uintptr(ht))
	old := call(g32, "SelectObject", mem, bmp)
	call(g32, "BitBlt", mem, 0, 0, uintptr(l), uintptr(ht), ecran, uintptr(x), uintptr(y), 0x00CC0020)
	call(g32, "SelectObject", mem, old)
	call(g32, "GetDIBits", mem, bmp, 0, uintptr(ht), uintptr(unsafe.Pointer(&pix[0])), uintptr(unsafe.Pointer(&bi)), 0)
	call(g32, "DeleteObject", bmp)
	call(g32, "DeleteDC", mem)
	call(u32, "ReleaseDC", 0, ecran)
	return pix
}

// remonteeVisible regarde a l'ecran si la barre de remontee est affichee.
func remonteeVisible(h uintptr) bool {
	o, l, ht := zoneJeu(h)
	if l < 200 || ht < 200 {
		return false
	}
	x, y := o.x+int32(float64(l)*railX0), o.y+int32(float64(ht)*railY0)
	w1, h1 := int32(float64(l)*(railX1-railX0)), int32(float64(ht)*(railY1-railY0))
	return voitRemontee(capturer(x, y, w1, h1), int(w1), int(h1))
}

// imageObjets rend l'empreinte de la barre d'objets a l'ecran.
func imageObjets(h uintptr) []float32 {
	o, l, ht := zoneJeu(h)
	x, y := o.x+int32(float64(l)*objetsX0), o.y+int32(float64(ht)*objetsY0)
	w1, h1 := int32(float64(l)*(objetsX1-objetsX0)), int32(float64(ht)*(objetsY1-objetsY0))
	return empreinte(capturer(x, y, w1, h1), int(w1), int(h1), int(ht)/400+1)
}

// boutonShake rend la place du bouton SHAKE a l'ecran.
func boutonShake(h uintptr) (point, bool) {
	o, l, ht := zoneJeu(h)
	if l < 200 || ht < 200 {
		return point{}, false
	}
	x, y, ok := trouverShake(capturer(o.x, o.y, l, ht), int(l), int(ht))
	return point{o.x + int32(x), o.y + int32(y)}, ok
}

// cliquerSur fait un clic court, seulement si le jeu est bien sous la souris.
func cliquerSur(h uintptr, p point) bool {
	if dessous(p) != h {
		return false
	}
	bas, haut, _ := boutons()
	arrive := false
	for essai := 0; essai < 8 && !arrive; essai++ { // la souris n'y est pas toujours tout de suite
		call(u32, "SetCursorPos", uintptr(p.x), uintptr(p.y))
		time.Sleep(10 * time.Millisecond)
		call(u32, "mouse_event", 1, 1, 0, 0, 0)
		call(u32, "mouse_event", 1, 0xFFFFFFFF, 0, 0, 0)
		time.Sleep(12 * time.Millisecond)
		var q point
		call(u32, "GetCursorPos", uintptr(unsafe.Pointer(&q)))
		dx, dy := q.x-p.x, q.y-p.y
		arrive = dx*dx+dy*dy <= 25
	}
	if !arrive {
		return false
	}
	if fenetreActive() != h || !sourisDansJeu(h) {
		return false
	}
	call(u32, "mouse_event", bas, 0, 0, 0, 0)
	time.Sleep(25 * time.Millisecond)
	call(u32, "mouse_event", haut, 0, 0, 0, 0)
	return true
}
