//go:build windows

package main

import (
	"runtime"
	"sync"
	"syscall"
	"testing"
	"unsafe"
)

// creuse remplit la pile avant l'appel, pour que Go doive la deplacer en route.
//
//go:noinline
func creuse(n int, h uintptr) int32 {
	var t [64]byte
	t[n%64] = 1
	if n == 0 {
		_, l, _ := zoneJeu(h)
		return l
	}
	return creuse(n-1, h) + int32(t[(n+1)%64])
}

func TestLectureWindows(t *testing.T) {
	h := call(u32, "GetDesktopWindow")
	_, vrai, _ := zoneJeu(h)
	if vrai <= 0 {
		t.Skip("pas d'ecran")
	}
	faux := 0
	var mu sync.Mutex
	for tour := 0; tour < 60; tour++ {
		var wg sync.WaitGroup
		for n := 0; n < 400; n++ {
			wg.Add(1)
			go func(n int) {
				defer wg.Done()
				if creuse(n, h) != vrai {
					mu.Lock()
					faux++
					mu.Unlock()
				}
			}(n)
		}
		wg.Wait()
	}
	if faux > 0 {
		t.Errorf("%d lectures fausses sur 24000", faux)
	}
}

var puits []uint16

// menage libere la memoire inutilisee puis ecrit par-dessus.
func menage() uintptr {
	runtime.GC()
	for i := 0; i < 50; i++ {
		puits = make([]uint16, 30)
		for k := range puits {
			puits[k] = 'X'
		}
	}
	return 64
}

func TestTexteWindows(t *testing.T) {
	const s = "Ligne à l'eau, shake en cours"
	faux := 0
	for i := 0; i < 300; i++ {
		out := make([]uint16, 64)
		call(k32, "lstrcpynW", uintptr(unsafe.Pointer(&out[0])), uintptr(w(s)), menage())
		if syscall.UTF16ToString(out) != s {
			faux++
		}
	}
	if faux > 0 {
		t.Errorf("%d textes faux sur 300", faux)
	}
}
