//go:build windows

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestPlusRecent(t *testing.T) {
	for _, c := range []struct {
		a, b string
		veut bool
	}{
		{"v1.4.1", "1.4.0", true},
		{"v1.10.0", "1.9.9", true},
		{"v2.0.0", "1.9.9", true},
		{"v1.4.0", "1.4.0", false},
		{"v1.3.9", "1.4.0", false},
	} {
		if got := plusRecent(c.a, c.b); got != c.veut {
			t.Errorf("plusRecent(%s, %s) = %v", c.a, c.b, got)
		}
	}
}

// Un faux GitHub propose une version : l'appli ne doit remplacer son .exe que si
// la version est plus recente et l'empreinte exacte. Le programme remplace ici est
// celui du test, remis en place a la fin.
func TestVerifierMaj(t *testing.T) {
	moi, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	neuf := []byte("nouvelle version")
	h := sha256.Sum256(neuf)
	bonne := "sha256:" + hex.EncodeToString(h[:])

	for _, c := range []struct {
		nom, tag, empreinte, etat string
		installe                  bool
	}{
		{"meme version", "v1.4.0", bonne, "À jour", false},
		{"fichier abime", "v1.4.1", "sha256:00", "Mise à jour refusée : fichier abîmé", false},
		{"sans empreinte", "v1.4.1", "", "Mise à jour refusée : fichier abîmé", false},
		{"nouvelle version", "v1.4.1", bonne, "Redémarrer pour passer en v1.4.1", true},
	} {
		t.Run(c.nom, func(t *testing.T) {
			mux := http.NewServeMux()
			srv := httptest.NewServer(mux)
			defer srv.Close()
			mux.HandleFunc("/repos/compte/depot/releases/latest", func(w http.ResponseWriter, _ *http.Request) {
				fmt.Fprintf(w, `{"tag_name":%q,"assets":[{"name":%q,"browser_download_url":%q,"digest":%q}]}`,
					c.tag, nomFichier, srv.URL+"/exe", c.empreinte)
			})
			mux.HandleFunc("/exe", func(w http.ResponseWriter, _ *http.Request) { w.Write(neuf) })

			API, Depot, Version = srv.URL, "compte/depot", "1.4.0"
			majPrete.Store(false)
			verifierMaj()

			b, err := os.ReadFile(moi)
			if err != nil {
				t.Fatal(err)
			}
			installe := bytes.Equal(b, neuf)
			if installe {
				os.Remove(moi)
				if err := os.Rename(moi+".old", moi); err != nil {
					t.Fatal(err)
				}
			}
			if etat := etatMaj.Load(); etat != c.etat || installe != c.installe || majPrete.Load() != c.installe {
				t.Errorf("etat %q, installe %v", etat, installe)
			}
		})
	}
}
