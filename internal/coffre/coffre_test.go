package coffre

import (
	"bytes"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestChiffrerPuisDechiffrer(t *testing.T) {
	cle, err := Charger(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, taille := range []int{0, 1, tailleMorceau - 1, tailleMorceau, tailleMorceau + 1, 3*tailleMorceau + 17} {
		clair := make([]byte, taille)
		rand.Read(clair)
		var chiffre bytes.Buffer
		if err := cle.Chiffrer(&chiffre, bytes.NewReader(clair)); err != nil {
			t.Fatal(err)
		}
		if taille > 32 && bytes.Contains(chiffre.Bytes(), clair[:32]) {
			t.Fatal("le contenu est resté lisible")
		}
		var relu bytes.Buffer
		if err := cle.Dechiffrer(&relu, bytes.NewReader(chiffre.Bytes())); err != nil {
			t.Fatalf("%d octets : %v", taille, err)
		}
		if !bytes.Equal(relu.Bytes(), clair) {
			t.Fatalf("%d octets : contenu différent", taille)
		}
	}
}

func TestFichierRefuse(t *testing.T) {
	cle, _ := Charger(t.TempDir())
	autre, _ := Charger(t.TempDir())
	clair := make([]byte, 2*tailleMorceau+5)
	var chiffre bytes.Buffer
	cle.Chiffrer(&chiffre, bytes.NewReader(clair))
	b := chiffre.Bytes()

	morceau := tailleMorceau + 16
	essais := map[string][]byte{
		"autre clé":           b,
		"coupé à un morceau":  b[:enteteFichier+morceau],
		"coupé au milieu":     b[:len(b)-3],
		"un octet changé":     append(append([]byte{}, b[:100]...), append([]byte{b[100] ^ 1}, b[101:]...)...),
		"morceaux échangés":   echanger(b, morceau),
		"dernier morceau ôté": b[:enteteFichier+2*morceau],
	}
	for nom, donnees := range essais {
		c := cle
		if nom == "autre clé" {
			c = autre
		}
		var relu bytes.Buffer
		if err := c.Dechiffrer(&relu, bytes.NewReader(donnees)); !errors.Is(err, ErrMauvaiseCle) {
			t.Errorf("%s : %v", nom, err)
		}
	}
	if err := cle.Dechiffrer(&bytes.Buffer{}, strings.NewReader("SQLite format 3")); err == nil {
		t.Error("un fichier non chiffré est accepté")
	}
}

func TestCleGardeeEtRecopiee(t *testing.T) {
	donnees := t.TempDir()
	c1, err := Charger(donnees)
	if err != nil {
		t.Fatal(err)
	}
	c2, _ := Charger(donnees)
	if c1 != c2 {
		t.Fatal("la clé change à chaque chargement")
	}
	texte := c1.Texte()
	if len(texte) != 52+12 {
		t.Fatalf("clé : %q", texte)
	}
	relue, err := LireTexte(" " + strings.ToLower(strings.ReplaceAll(texte, "-", " ")) + "\n")
	if err != nil || relue != c1 {
		t.Fatalf("clé recopiée : %v", err)
	}
	if _, err := LireTexte(texte[:20]); err != ErrCleInvalide {
		t.Fatal("une clé incomplète est acceptée")
	}
	b, _ := os.ReadFile(filepath.Join(donnees, NomFichierCle))
	if !strings.HasPrefix(string(b), texte+"\r\n") {
		t.Fatalf("fichier de la clé : %q", b)
	}
}

// echanger renvoie une copie de b où les deux premiers morceaux sont inversés.
func echanger(b []byte, morceau int) []byte {
	e := enteteFichier
	var r []byte
	r = append(r, b[:e]...)
	r = append(r, b[e+morceau:e+2*morceau]...)
	r = append(r, b[e:e+morceau]...)
	return append(r, b[e+2*morceau:]...)
}
