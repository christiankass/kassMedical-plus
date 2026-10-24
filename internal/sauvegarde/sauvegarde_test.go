package sauvegarde

import (
	"bytes"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/coffre"
	_ "modernc.org/sqlite"
)

func ouvrir(t *testing.T, chemin string) *sql.DB {
	t.Helper()
	os.MkdirAll(filepath.Dir(chemin), 0o700)
	db, err := sql.Open("sqlite", chemin)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func compter(t *testing.T, chemin string) int {
	t.Helper()
	db := ouvrir(t, chemin)
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM patient`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	db.Close()
	return n
}

func TestSauvegardeEtRestauration(t *testing.T) {
	donnees := t.TempDir()
	plat := ouvrir(t, filepath.Join(donnees, "plateforme.db"))
	cli := ouvrir(t, filepath.Join(donnees, "cliniques", "demo.db"))
	plat.Exec(`CREATE TABLE compte (nom TEXT)`)
	cli.Exec(`PRAGMA journal_mode=WAL`)
	cli.Exec(`CREATE TABLE patient (nom TEXT)`)
	cli.Exec(`INSERT INTO patient VALUES ('Mbuyi'), ('Kasongo')`)
	bases := []Base{{"plateforme.db", plat}, {filepath.Join("cliniques", "demo.db"), cli}}

	jour := time.Date(2026, 10, 23, 2, 0, 0, 0, time.Local)
	nom, faite, err := Faire(donnees, bases, jour)
	if err != nil || !faite || nom != "jour-2026-10-23" {
		t.Fatalf("Faire = %q %v %v", nom, faite, err)
	}
	if _, faite, _ := Faire(donnees, bases, jour); faite {
		t.Fatal("la sauvegarde du jour est refaite")
	}
	copie := filepath.Join(Dossier(donnees), nom, "cliniques", "demo.db")
	if _, err := os.Stat(copie); !os.IsNotExist(err) {
		t.Fatal("une copie en clair est restée")
	}
	if b, err := os.ReadFile(copie + coffre.Extension); err != nil || bytes.Contains(b, []byte("Mbuyi")) || bytes.Contains(b, []byte("SQLite format")) {
		t.Fatalf("copie chiffrée : %v", err)
	}
	cle, err := coffre.Charger(donnees)
	if err != nil {
		t.Fatal(err)
	}
	relue := filepath.Join(t.TempDir(), "demo.db")
	if err := cle.DechiffrerFichier(copie+coffre.Extension, relue); err != nil {
		t.Fatal(err)
	}
	if n := compter(t, relue); n != 2 {
		t.Fatalf("sauvegarde : %d patients", n)
	}

	// Après la sauvegarde : un patient de plus, et une nouvelle clinique.
	cli.Exec(`INSERT INTO patient VALUES ('Ilunga')`)
	nouvelle := ouvrir(t, filepath.Join(donnees, "cliniques", "autre.db"))
	nouvelle.Exec(`CREATE TABLE patient (nom TEXT)`)
	plat.Close()
	cli.Close()
	nouvelle.Close()

	if _, err := Restaurer(donnees, "2026-01-01", cle); err != ErrInconnue {
		t.Fatalf("sauvegarde inconnue : %v", err)
	}
	if _, err := Restaurer(donnees, "../cliniques", cle); err != ErrInconnue {
		t.Fatalf("chemin dangereux : %v", err)
	}
	// Avec une autre clé, rien n'est touché.
	autre, _ := coffre.Charger(t.TempDir())
	if _, err := Restaurer(donnees, "2026-10-23", autre); !errors.Is(err, coffre.ErrMauvaiseCle) {
		t.Fatalf("autre clé : %v", err)
	}
	if n := compter(t, filepath.Join(donnees, "cliniques", "demo.db")); n != 3 {
		t.Fatalf("après un essai avec une autre clé : %d patients", n)
	}
	if l := Autres(donnees); len(l) != 0 {
		t.Fatalf("copies mises de côté pour rien : %v", l)
	}
	cote, err := Restaurer(donnees, "2026-10-23", cle)
	if err != nil {
		t.Fatal(err)
	}
	if n := compter(t, filepath.Join(donnees, "cliniques", "demo.db")); n != 2 {
		t.Fatalf("après restauration : %d patients", n)
	}
	if _, err := os.Stat(filepath.Join(donnees, "cliniques", "autre.db")); !os.IsNotExist(err) {
		t.Fatal("la clinique créée après la sauvegarde est restée")
	}
	if _, err := os.Stat(filepath.Join(cote, "cliniques", "demo.db")); !os.IsNotExist(err) {
		t.Fatal("l'état mis de côté est en clair")
	}
	if _, err := os.Stat(filepath.Join(cote, "cliniques", "autre.db"+coffre.Extension)); err != nil {
		t.Fatal("la clinique récente n'a pas été mise de côté")
	}

	// On peut revenir à l'état mis de côté.
	if _, err := Restaurer(donnees, filepath.Base(cote), cle); err != nil {
		t.Fatal(err)
	}
	if n := compter(t, filepath.Join(donnees, "cliniques", "demo.db")); n != 3 {
		t.Fatalf("retour à l'état d'avant : %d patients", n)
	}
	if _, err := os.Stat(filepath.Join(donnees, "cliniques", "autre.db")); err != nil {
		t.Fatal("la clinique récente n'est pas revenue")
	}
}

// Les sauvegardes faites avant le chiffrement (en clair) se restaurent
// toujours.
func TestAncienneSauvegardeEnClair(t *testing.T) {
	donnees := t.TempDir()
	vieille := ouvrir(t, filepath.Join(Dossier(donnees), "jour-2026-10-20", "cliniques", "demo.db"))
	vieille.Exec(`CREATE TABLE patient (nom TEXT)`)
	vieille.Exec(`INSERT INTO patient VALUES ('Mbuyi')`)
	vieille.Close()
	cle, _ := coffre.Charger(donnees)
	if _, err := Restaurer(donnees, "2026-10-20", cle); err != nil {
		t.Fatal(err)
	}
	if n := compter(t, filepath.Join(donnees, "cliniques", "demo.db")); n != 1 {
		t.Fatalf("%d patients", n)
	}
}

func TestElagage(t *testing.T) {
	donnees := t.TempDir()
	db := ouvrir(t, filepath.Join(donnees, "plateforme.db"))
	db.Exec(`CREATE TABLE t (x)`)
	debut := time.Date(2026, 9, 1, 3, 0, 0, 0, time.Local)
	for i := 0; i < Garder+5; i++ {
		if _, _, err := Faire(donnees, []Base{{"plateforme.db", db}}, debut.AddDate(0, 0, i)); err != nil {
			t.Fatal(err)
		}
	}
	os.MkdirAll(filepath.Join(Dossier(donnees), "avant-n50"), 0o700)
	l := Liste(donnees)
	if len(l) != Garder || l[0] != NomDuJour(debut.AddDate(0, 0, Garder+4)) {
		t.Fatalf("liste : %v", l)
	}
	if _, err := os.Stat(filepath.Join(Dossier(donnees), "avant-n50")); err != nil {
		t.Fatal("une sauvegarde d'avant mise à jour a été effacée")
	}
}
