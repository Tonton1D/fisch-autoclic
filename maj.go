//go:build windows

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// Remplis a la compilation (-ldflags -X).
var (
	Version = "0.0.0"
	Depot   = "" // "compte/depot"
	API     = "https://api.github.com"
)

const nomFichier = "Fisch-AutoClic.exe"

var (
	etatMaj  atomic.Value // texte du bas de la fenetre
	majPrete atomic.Bool
	majCours atomic.Bool
)

func plusRecent(a, b string) bool {
	x, y := strings.Split(strings.TrimPrefix(a, "v"), "."), strings.Split(strings.TrimPrefix(b, "v"), ".")
	for i := 0; i < 3; i++ {
		var p, q int
		if i < len(x) {
			p, _ = strconv.Atoi(x[i])
		}
		if i < len(y) {
			q, _ = strconv.Atoi(y[i])
		}
		if p != q {
			return p > q
		}
	}
	return false
}

func lire(url string, max int64) ([]byte, error) {
	c := http.Client{Timeout: 2 * time.Minute}
	r, err := c.Get(url)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return nil, errors.New(r.Status)
	}
	return io.ReadAll(io.LimitReader(r.Body, max))
}

// verifierMaj telecharge la derniere version, controle son empreinte et la met
// a la place du programme. L'ancienne version tourne jusqu'au redemarrage.
func verifierMaj() {
	if Depot == "" {
		etatMaj.Store("Mises à jour pas encore reliées")
		return
	}
	if majPrete.Load() || !majCours.CompareAndSwap(false, true) {
		return
	}
	defer majCours.Store(false)
	etatMaj.Store("Recherche de mise à jour…")
	b, err := lire(API+"/repos/"+Depot+"/releases/latest", 4<<20)
	if err != nil {
		etatMaj.Store("Mise à jour impossible à vérifier")
		return
	}
	var rel struct {
		Tag    string `json:"tag_name"`
		Assets []struct {
			Nom    string `json:"name"`
			URL    string `json:"browser_download_url"`
			Digest string `json:"digest"`
		} `json:"assets"`
	}
	if json.Unmarshal(b, &rel) != nil {
		etatMaj.Store("Mise à jour impossible à vérifier")
		return
	}
	if !plusRecent(rel.Tag, Version) {
		etatMaj.Store("À jour")
		return
	}
	for _, a := range rel.Assets {
		if a.Nom != nomFichier {
			continue
		}
		etatMaj.Store("Téléchargement de " + rel.Tag + "…")
		exe, err := lire(a.URL, 100<<20)
		if err != nil {
			etatMaj.Store("Téléchargement raté")
			return
		}
		h := sha256.Sum256(exe)
		if a.Digest != "sha256:"+hex.EncodeToString(h[:]) {
			etatMaj.Store("Mise à jour refusée : fichier abîmé")
			return
		}
		if err := remplacer(exe); err != nil {
			etatMaj.Store("Dossier protégé : déplace l'appli")
			return
		}
		majPrete.Store(true)
		etatMaj.Store("Redémarrer pour passer en " + rel.Tag)
		return
	}
	etatMaj.Store("À jour")
}

func remplacer(neuf []byte) error {
	moi, err := os.Executable()
	if err != nil {
		return err
	}
	if err := os.WriteFile(moi+".new", neuf, 0o755); err != nil {
		return err
	}
	os.Remove(moi + ".old")
	if err := os.Rename(moi, moi+".old"); err != nil {
		os.Remove(moi + ".new")
		return err
	}
	if err := os.Rename(moi+".new", moi); err != nil {
		os.Rename(moi+".old", moi)
		return err
	}
	return nil
}

var chemin, _ = os.Executable() // avant tout renommage

func relancer() bool { return exec.Command(chemin, "--maj").Start() == nil }

func nettoyer() {
	for i := 0; i < 10; i++ {
		if err := os.Remove(chemin + ".old"); err == nil || os.IsNotExist(err) {
			return
		}
		time.Sleep(time.Second)
	}
}
