package miseajour

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/christiankass/kassmedical-plus/internal/coffre"
)

// publication imite le dépôt public : une fiche signée et un programme.
type publication struct {
	fiche, sig, programme []byte
}

func publier(t *testing.T, cle ed25519.PrivateKey, numero int, programme []byte) publication {
	t.Helper()
	s := sha256.Sum256(programme)
	fiche, _ := json.Marshal(Fiche{Numero: numero, Sha256: hex.EncodeToString(s[:]), Taille: int64(len(programme))})
	return publication{fiche, []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(cle, fiche))), programme}
}

func serveurDe(p *publication) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest/download/derniere.json":
			w.Write(p.fiche)
		case "/latest/download/derniere.json.sig":
			w.Write(p.sig)
		case "/download/n7/kassmedical.exe":
			w.Write(p.programme)
		default:
			http.NotFound(w, r)
		}
	}))
}

func TestMiseAJour(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	p := publier(t, priv, 7, []byte("nouveau programme"))
	srv := serveurDe(&p)
	defer srv.Close()
	g := &Gestionnaire{Actuelle: 5, Base: srv.URL, Cle: pub, Client: srv.Client()}
	ctx := context.Background()

	f, err := g.Verifier(ctx)
	if err != nil || f == nil || f.Numero != 7 {
		t.Fatal(f, err)
	}

	// Le programme remplace l'actuel, qui devient « ancien ».
	dossier := t.TempDir()
	exe := filepath.Join(dossier, "kassmedical.exe")
	os.WriteFile(exe, []byte("ancien programme"), 0o755)
	if _, err := g.Installer(ctx, exe); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "nouveau programme" {
		t.Fatalf("programme : %q", b)
	}
	// L'écran voit le téléchargement terminé : 100 %.
	if e := g.Etat(); e.Total != int64(len("nouveau programme")) || e.Telecharge != e.Total {
		t.Fatalf("avancement : %d / %d", e.Telecharge, e.Total)
	}
	if _, err := os.Stat(cheminAncien(exe)); err != nil {
		t.Fatal("l'ancien programme doit être gardé jusqu'au redémarrage")
	}
	Nettoyer(exe)
	if _, err := os.Stat(cheminAncien(exe)); !os.IsNotExist(err) {
		t.Fatal("l'ancien programme doit être effacé")
	}

	// Une version égale ou plus ancienne n'est pas proposée.
	g.Actuelle = 7
	if f, err := g.Verifier(ctx); err != nil || f != nil {
		t.Fatal(f, err)
	}
}

func TestMiseAJourRefusee(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	_, pirate, _ := ed25519.GenerateKey(rand.Reader)
	ctx := context.Background()

	// Fiche signée par une autre clé : refusée.
	p := publier(t, pirate, 7, []byte("faux"))
	srv := serveurDe(&p)
	defer srv.Close()
	g := &Gestionnaire{Actuelle: 5, Base: srv.URL, Cle: pub, Client: srv.Client()}
	if _, err := g.Verifier(ctx); !errors.Is(err, ErrSignature) {
		t.Fatalf("mauvaise clé : %v", err)
	}

	// Bonne fiche mais programme remplacé : refusé, l'actuel reste en place.
	p = publier(t, priv, 7, []byte("vrai programme"))
	p.programme = []byte("faux programme")
	if _, err := g.Verifier(ctx); err != nil {
		t.Fatal(err)
	}
	dossier := t.TempDir()
	exe := filepath.Join(dossier, "kassmedical.exe")
	os.WriteFile(exe, []byte("actuel"), 0o755)
	if _, err := g.Installer(ctx, exe); err == nil {
		t.Fatal("programme abîmé accepté")
	}
	if b, _ := os.ReadFile(exe); string(b) != "actuel" {
		t.Fatalf("le programme actuel a été touché : %q", b)
	}
	if _, err := os.Stat(filepath.Join(dossier, "kassmedical.nouveau.exe")); !os.IsNotExist(err) {
		t.Fatal("le téléchargement raté doit être effacé")
	}
}

func TestSauvegarde(t *testing.T) {
	d := t.TempDir()
	os.MkdirAll(filepath.Join(d, "cliniques"), 0o700)
	os.WriteFile(filepath.Join(d, "plateforme.db"), []byte("p"), 0o600)
	os.WriteFile(filepath.Join(d, "cliniques", "demo.db"), []byte("c"), 0o600)
	for n := 1; n <= GarderSauvegardes+2; n++ {
		if err := Sauvegarder(d, n); err != nil {
			t.Fatal(err)
		}
	}
	cle, _ := coffre.Charger(d)
	relue := filepath.Join(t.TempDir(), "demo.db")
	if err := cle.DechiffrerFichier(filepath.Join(d, "sauvegardes", "avant-n7", "cliniques", "demo.db"+coffre.Extension), relue); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(relue); string(b) != "c" {
		t.Fatal("base de la clinique non sauvegardée")
	}
	l, _ := os.ReadDir(filepath.Join(d, "sauvegardes"))
	if len(l) != GarderSauvegardes {
		t.Fatalf("%d sauvegardes gardées", len(l))
	}
	if _, err := os.Stat(filepath.Join(d, "sauvegardes", "avant-n1")); !os.IsNotExist(err) {
		t.Fatal("la plus ancienne doit être effacée")
	}
}
