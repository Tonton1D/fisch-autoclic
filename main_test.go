//go:build windows

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReglages(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	os.MkdirAll(filepath.Dir(fichierReglages()), 0o755)
	// fichier d'une version sans les cages : le reste est garde, la cage a sa valeur de depart
	os.WriteFile(fichierReglages(), []byte(`{"Vitesse":7,"Maintien":6,"Relance":0,"Souris":true,"Retour":false,"Son":false,"Devant":true}`), 0o644)
	charger()
	if cage.Load() != 20 || maintien.Load() != 6 || relance.Load() != 0 || vitesse.Load() != 7 || retour.Load() || son.Load() || !topmost {
		t.Errorf("ancien fichier mal lu : cage %d, maintien %d, relance %d, vitesse %d", cage.Load(), maintien.Load(), relance.Load(), vitesse.Load())
	}
	cage.Store(13)
	sauver()
	cage.Store(99)
	charger()
	if cage.Load() != 13 || maintien.Load() != 6 {
		t.Errorf("cage %d et maintien %d apres reouverture", cage.Load(), maintien.Load())
	}
}

// Chaque interrupteur et chaque curseur dessine doit repondre la ou il est.
func TestZones(t *testing.T) {
	for i, z := range []int{zLancer, zShake, zCages} {
		if got := zone(324, float32(yModes+i*pasModes+28)); got != z {
			t.Errorf("mode %d : zone %d", i, got)
		}
	}
	for i, z := range []int{zMaintien, zRelance, zVitesse, zCage} {
		if got := zone(190, float32(yCurseurs+i*pasCurseurs+37)); got != z {
			t.Errorf("curseur %d : zone %d", i, got)
		}
	}
	for i, z := range []int{zSouris, zRetour, zSon, zDevant} {
		if got := zone(338, float32(yOptions+i*pasOptions+12)); got != z {
			t.Errorf("option %d : zone %d", i, got)
		}
	}
	if got := zone(100, yPied+25); got != zMaj {
		t.Errorf("bas de la fenetre : zone %d", got)
	}
}

func TestToucheCage(t *testing.T) {
	if vk := call(u32, "MapVirtualKeyW", toucheCage, 3); vk != 'E' {
		t.Errorf("la touche des cages donne %#x au lieu de E", vk)
	}
}
