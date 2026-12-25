//go:build windows

package main

import (
	"math"
	"syscall"
	"unsafe"
)

var (
	u32 = syscall.NewLazyDLL("user32.dll")
	k32 = syscall.NewLazyDLL("kernel32.dll")
	g32 = syscall.NewLazyDLL("gdi32.dll")
	gdp = syscall.NewLazyDLL("gdiplus.dll")
	s32 = syscall.NewLazyDLL("shell32.dll")
	dwm = syscall.NewLazyDLL("dwmapi.dll")
)

type wndClass struct {
	size, style                        uint32
	proc                               uintptr
	clsExtra, wndExtra                 int32
	inst, icon, cursor, bg, menu, name uintptr
	iconSm                             uintptr
}

type msgT struct {
	hwnd    uintptr
	message uint32
	wp, lp  uintptr
	time    uint32
	x, y    int32
	private uint32
}

type rect struct{ l, t, r, b int32 }

type paintStruct struct {
	hdc             uintptr
	erase           int32
	rc              rect
	restore, incUpd int32
	reserved        [32]byte
}

type rectF struct{ x, y, w, h float32 }

// call appelle une fonction Windows. La directive garde en place, le temps de
// l'appel, la memoire dont on donne l'adresse : sans elle, Go peut la deplacer et
// Windows lit ou ecrit a cote. Il faut pour cela ecrire uintptr(...) directement
// dans les parametres de call, jamais dans une variable avant.
//
//go:uintptrescapes
func call(d *syscall.LazyDLL, nom string, a ...uintptr) uintptr {
	p := d.NewProc(nom)
	if p.Find() != nil {
		return 0
	}
	r, _, _ := p.Call(a...)
	return r
}

// w rend un texte au format Windows, a passer a call sous la forme uintptr(w(s)).
func w(s string) unsafe.Pointer {
	p, _ := syscall.UTF16PtrFromString(s)
	return unsafe.Pointer(p)
}

func f(v float32) uintptr { return uintptr(math.Float32bits(v)) }

// ---- dessin GDI+ ; toutes les coordonnees sont en pixels logiques (96 ppp) ----

type toile struct{ g uintptr }

const (
	gauche = iota
	centre
	droite
)

var polices = map[string]uintptr{}

func gdiStart() {
	in := struct {
		v    uint32
		cb   uintptr
		a, b int32
	}{v: 1}
	var tok uintptr
	call(gdp, "GdiplusStartup", uintptr(unsafe.Pointer(&tok)), uintptr(unsafe.Pointer(&in)), 0)
}

func police(taille float32, titre bool) uintptr {
	cle := string(rune(int(taille*4))) + map[bool]string{true: "t", false: "n"}[titre]
	if p, ok := polices[cle]; ok {
		return p
	}
	noms, style := []string{"Segoe UI", "Tahoma"}, uintptr(0)
	if titre {
		noms, style = []string{"Bahnschrift", "Segoe UI", "Tahoma"}, 1
	}
	var fam, p uintptr
	for _, n := range noms {
		if call(gdp, "GdipCreateFontFamilyFromName", uintptr(w(n)), 0, uintptr(unsafe.Pointer(&fam))) == 0 && fam != 0 {
			break
		}
	}
	if fam == 0 {
		call(gdp, "GdipGetGenericFontFamilySansSerif", uintptr(unsafe.Pointer(&fam)))
	}
	call(gdp, "GdipCreateFont", fam, f(taille), style, 2, uintptr(unsafe.Pointer(&p)))
	polices[cle] = p
	return p
}

func pinceau(c uint32) uintptr {
	var b uintptr
	call(gdp, "GdipCreateSolidFill", uintptr(c), uintptr(unsafe.Pointer(&b)))
	return b
}

func (t toile) rect(c uint32, x, y, l, h float32) {
	b := pinceau(c)
	call(gdp, "GdipFillRectangle", t.g, b, f(x), f(y), f(l), f(h))
	call(gdp, "GdipDeleteBrush", b)
}

func (t toile) rond(c uint32, cx, cy, r float32) {
	b := pinceau(c)
	call(gdp, "GdipFillEllipse", t.g, b, f(cx-r), f(cy-r), f(2*r), f(2*r))
	call(gdp, "GdipDeleteBrush", b)
}

func (t toile) demi(c uint32, cx, cy, r, debut, angle float32) {
	b := pinceau(c)
	call(gdp, "GdipFillPie", t.g, b, f(cx-r), f(cy-r), f(2*r), f(2*r), f(debut), f(angle))
	call(gdp, "GdipDeleteBrush", b)
}

func (t toile) boite(c uint32, x, y, l, h, r float32) {
	var p uintptr
	call(gdp, "GdipCreatePath", 0, uintptr(unsafe.Pointer(&p)))
	d := 2 * r
	call(gdp, "GdipAddPathArc", p, f(x), f(y), f(d), f(d), f(180), f(90))
	call(gdp, "GdipAddPathArc", p, f(x+l-d), f(y), f(d), f(d), f(270), f(90))
	call(gdp, "GdipAddPathArc", p, f(x+l-d), f(y+h-d), f(d), f(d), f(0), f(90))
	call(gdp, "GdipAddPathArc", p, f(x), f(y+h-d), f(d), f(d), f(90), f(90))
	call(gdp, "GdipClosePathFigure", p)
	b := pinceau(c)
	call(gdp, "GdipFillPath", t.g, b, p)
	call(gdp, "GdipDeleteBrush", b)
	call(gdp, "GdipDeletePath", p)
}

func (t toile) polygone(c uint32, pts []float32) {
	b := pinceau(c)
	call(gdp, "GdipFillPolygon", t.g, b, uintptr(unsafe.Pointer(&pts[0])), uintptr(len(pts)/2), 0)
	call(gdp, "GdipDeleteBrush", b)
}

func (t toile) courbe(c uint32, ep float32, pts []float32) {
	var p uintptr
	call(gdp, "GdipCreatePen1", uintptr(c), f(ep), 2, uintptr(unsafe.Pointer(&p)))
	call(gdp, "GdipDrawBezier", t.g, p, f(pts[0]), f(pts[1]), f(pts[2]), f(pts[3]), f(pts[4]), f(pts[5]), f(pts[6]), f(pts[7]))
	call(gdp, "GdipDeletePen", p)
}

func (t toile) texte(s string, c uint32, taille float32, titre bool, x, y, l, h float32, align int) {
	var fm uintptr
	call(gdp, "GdipCreateStringFormat", 0x1000, 0, uintptr(unsafe.Pointer(&fm)))
	call(gdp, "GdipSetStringFormatAlign", fm, uintptr(align))
	call(gdp, "GdipSetStringFormatLineAlign", fm, 1)
	b := pinceau(c)
	r := rectF{x, y, l, h}
	call(gdp, "GdipDrawString", t.g, uintptr(w(s)), uintptr(0xFFFFFFFF), police(taille, titre), uintptr(unsafe.Pointer(&r)), fm, b)
	call(gdp, "GdipDeleteBrush", b)
	call(gdp, "GdipDeleteStringFormat", fm)
}
