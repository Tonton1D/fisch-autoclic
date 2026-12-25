//go:build windows

package main

import (
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

// Lecture de texte fournie par Windows 10 et 11 (Windows.Media.Ocr), sans rien installer.

var com = syscall.NewLazyDLL("combase.dll")

var (
	iidMoteurs = syscall.GUID{Data1: 0x5bffa85a, Data2: 0x3384, Data3: 0x3540, Data4: [8]byte{0x99, 0x40, 0x69, 0x91, 0x20, 0xd4, 0x28, 0xa8}}
	iidImages  = syscall.GUID{Data1: 0xdf0385db, Data2: 0x672f, Data3: 0x4a9d, Data4: [8]byte{0x80, 0x6e, 0xc2, 0x44, 0x2f, 0x34, 0x3e, 0x86}}
	iidTampons = syscall.GUID{Data1: 0x320b7e22, Data2: 0x3cb0, Data3: 0x4cdf, Data4: [8]byte{0x86, 0x63, 0x1d, 0x28, 0x91, 0x00, 0x65, 0xeb}}
	iidAttente = syscall.GUID{Data1: 0x36, Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
)

// objet est un objet Windows : un pointeur vers la table de ses fonctions.
type objet struct{ fn *[16]uintptr }

//go:uintptrescapes
func (o *objet) appel(n int, a ...uintptr) uintptr {
	r, _, _ := syscall.SyscallN(o.fn[n], append([]uintptr{uintptr(unsafe.Pointer(o))}, a...)...)
	return r
}

func (o *objet) rendre() {
	if o != nil {
		o.appel(2)
	}
}

func fabrique(classe string, iid *syscall.GUID) *objet {
	t, _ := syscall.UTF16FromString(classe)
	var nom uintptr
	call(com, "WindowsCreateString", uintptr(unsafe.Pointer(&t[0])), uintptr(len(t)-1), uintptr(unsafe.Pointer(&nom)))
	var o *objet
	call(com, "RoGetActivationFactory", nom, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&o)))
	call(com, "WindowsDeleteString", nom)
	return o
}

type lecteur struct{ moteur, images, tampons *objet }

// nouveauLecteur rend nil si Windows n'a pas de lecture de texte. Le lecteur ne sert
// que dans la goroutine qui l'a cree.
func nouveauLecteur() *lecteur {
	runtime.LockOSThread()
	call(com, "RoInitialize", 1)
	l := &lecteur{
		images:  fabrique("Windows.Graphics.Imaging.SoftwareBitmap", &iidImages),
		tampons: fabrique("Windows.Security.Cryptography.CryptographicBuffer", &iidTampons),
	}
	if m := fabrique("Windows.Media.Ocr.OcrEngine", &iidMoteurs); m != nil {
		m.appel(10, uintptr(unsafe.Pointer(&l.moteur))) // dans la langue de Windows
		m.rendre()
	}
	if l.images == nil || l.tampons == nil || l.moteur == nil {
		return nil
	}
	return l
}

// lire rend le texte d'une image en gris, un octet par pixel.
func (l *lecteur) lire(gris []byte, larg, haut int) string {
	if larg <= 0 || haut <= 0 || len(gris) < larg*haut {
		return ""
	}
	var tampon, image, travail, attente, resultat *objet
	defer func() {
		for _, o := range []*objet{resultat, attente, travail, image, tampon} {
			o.rendre()
		}
	}()
	l.tampons.appel(9, uintptr(larg*haut), uintptr(unsafe.Pointer(&gris[0])), uintptr(unsafe.Pointer(&tampon)))
	if tampon == nil {
		return ""
	}
	const gris8 = 62
	l.images.appel(9, uintptr(unsafe.Pointer(tampon)), gris8, uintptr(larg), uintptr(haut), uintptr(unsafe.Pointer(&image)))
	if image == nil {
		return ""
	}
	l.moteur.appel(6, uintptr(unsafe.Pointer(image)), uintptr(unsafe.Pointer(&travail)))
	if travail == nil {
		return ""
	}
	travail.appel(0, uintptr(unsafe.Pointer(&iidAttente)), uintptr(unsafe.Pointer(&attente)))
	if attente == nil {
		return ""
	}
	var etat int32 // 0 en cours, 1 fini
	for i := 0; i < 400 && etat == 0; i++ {
		if i > 0 {
			time.Sleep(5 * time.Millisecond)
		}
		attente.appel(7, uintptr(unsafe.Pointer(&etat)))
	}
	if etat != 1 {
		return ""
	}
	travail.appel(8, uintptr(unsafe.Pointer(&resultat)))
	if resultat == nil {
		return ""
	}
	var texte uintptr
	var n uint32
	resultat.appel(8, uintptr(unsafe.Pointer(&texte)))
	p := call(com, "WindowsGetStringRawBuffer", texte, uintptr(unsafe.Pointer(&n)))
	b := make([]uint16, n+1)
	call(k32, "lstrcpynW", uintptr(unsafe.Pointer(&b[0])), p, uintptr(len(b)))
	call(com, "WindowsDeleteString", texte)
	return syscall.UTF16ToString(b)
}

// texteMessage lit la zone du message de prise.
func (l *lecteur) texteMessage(h uintptr) string {
	o, larg, haut := zoneJeu(h)
	x, y := o.x+int32(float64(larg)*messageX0), o.y+int32(float64(haut)*messageY0)
	w1, h1 := int32(float64(larg)*(messageX1-messageX0)), int32(float64(haut)*(messageY1-messageY0))
	return lireMessage(capturer(x, y, w1, h1), int(w1), int(h1), int(haut)/350+1, l.lire)
}

// suivre compte les prises du poisson suivi, seulement pendant la peche et juste apres.
func suivre() {
	l := nouveauLecteur()
	if l == nil {
		return
	}
	suiviPret.Store(true)
	var s suivi
	for {
		time.Sleep(400 * time.Millisecond)
		t := time.Now()
		if mode.Load() != arret {
			suiviFin.Store(max(suiviFin.Load(), t.Add(10*time.Second).UnixMilli()))
		} else if t.UnixMilli() > suiviFin.Load() {
			continue
		}
		if h := call(u32, "GetForegroundWindow"); estRoblox(h) && s.voir(l.texteMessage(h), remontees.Load()) {
			poissons.Store(ajouterPrise(fichierPoissons(), poissons.Load()))
		}
	}
}
