package parametres

import (
	"database/sql"
	"errors"
	"testing"

	"github.com/christiankass/kassmedical-plus/internal/clinique"
)

func nouvelleClinique(t *testing.T) *sql.DB {
	t.Helper()
	reg, err := clinique.NouveauRegistre(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(reg.Fermer)
	c, err := reg.Creer("test", "Clinique Test")
	if err != nil {
		t.Fatal(err)
	}
	return c.DB
}

func saisie(t *testing.T, err error) {
	t.Helper()
	var e ErreurSaisie
	if !errors.As(err, &e) {
		t.Fatalf("attendu une erreur de saisie, obtenu %v", err)
	}
}

func TestPaysFixeLesMonnaies(t *testing.T) {
	db := nouvelleClinique(t)
	if err := DefinirPays(db, "CD"); err != nil {
		t.Fatal(err)
	}
	c, _ := LireCoordonnees(db)
	if c.Monnaie != "CDF" || c.MonnaieSecondaire != "USD" || c.NomPays != "RD Congo" {
		t.Fatalf("coordonnées : %+v", c)
	}
	saisie(t, DefinirPays(db, "FR"))
}

func TestCoordonnees(t *testing.T) {
	db := nouvelleClinique(t)
	if err := ModifierCoordonnees(db, "  Clinique   Sainte-Grâce ", "Av. de la Paix 12, Gombe", "+243 81 000 0000"); err != nil {
		t.Fatal(err)
	}
	c, _ := LireCoordonnees(db)
	if c.Nom != "Clinique Sainte-Grâce" || c.Adresse == "" {
		t.Fatalf("coordonnées : %+v", c)
	}
	saisie(t, ModifierCoordonnees(db, "  ", "", ""))
}

func TestLogo(t *testing.T) {
	db := nouvelleClinique(t)
	png := []byte("\x89PNG\r\n\x1a\n" + "reste de l'image")
	if err := DefinirLogo(db, png); err != nil {
		t.Fatal(err)
	}
	image, typ, err := Logo(db)
	if err != nil || typ != "image/png" || len(image) != len(png) {
		t.Fatalf("logo : %q %v", typ, err)
	}
	// Un fichier qui n'est pas une image est refusé, même nommé .png.
	saisie(t, DefinirLogo(db, []byte("<script>alert(1)</script>")))
	saisie(t, DefinirLogo(db, make([]byte, TailleMaxLogo+1)))
	if err := DefinirLogo(db, nil); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Logo(db); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("le logo n'a pas été retiré : %v", err)
	}
}

func TestListes(t *testing.T) {
	db := nouvelleClinique(t)
	mg, err := EnregistrerService(db, Service{Nom: "Médecine générale", Actif: true})
	if err != nil {
		t.Fatal(err)
	}
	// Même nom avec d'autres majuscules ou sans accents : refusé.
	saisie(t, func() error { _, err := EnregistrerService(db, Service{Nom: "medecine generale"}); return err }())
	saisie(t, func() error { _, err := EnregistrerService(db, Service{Nom: "MÉDECINE GÉNÉRALE"}); return err }())

	if _, err := EnregistrerSalle(db, Salle{Nom: "Cabinet 1", ServiceID: &mg, Actif: true}); err != nil {
		t.Fatal(err)
	}
	inconnu := int64(999)
	saisie(t, func() error { _, err := EnregistrerSalle(db, Salle{Nom: "Cabinet 2", ServiceID: &inconnu}); return err }())

	id, err := EnregistrerTypeConsultation(db, TypeConsultation{Nom: "Consultation générale", ServiceID: &mg, Prix: 15000, Actif: true})
	if err != nil {
		t.Fatal(err)
	}
	saisie(t, func() error {
		_, err := EnregistrerTypeConsultation(db, TypeConsultation{Nom: "X", Prix: -1})
		return err
	}())

	// Désactiver au lieu d'effacer.
	if _, err := EnregistrerTypeConsultation(db, TypeConsultation{ID: id, Nom: "Consultation générale", Prix: 20000, Actif: false}); err != nil {
		t.Fatal(err)
	}
	if _, err := EnregistrerTypeConsultation(db, TypeConsultation{ID: 999, Nom: "Y"}); !errors.Is(err, ErrIntrouvable) {
		t.Fatalf("err = %v, attendu ErrIntrouvable", err)
	}

	if _, err := EnregistrerOrganisme(db, Organisme{Nom: "Mutuelle des enseignants", Type: "mutuelle", TauxPriseEnCharge: 80, Actif: true}); err != nil {
		t.Fatal(err)
	}
	saisie(t, func() error { _, err := EnregistrerOrganisme(db, Organisme{Nom: "Z", Type: "banque"}); return err }())
	saisie(t, func() error {
		_, err := EnregistrerOrganisme(db, Organisme{Nom: "Z", Type: "autre", TauxPriseEnCharge: 120})
		return err
	}())

	tout, err := Lire(db)
	if err != nil {
		t.Fatal(err)
	}
	if len(tout.Services) < 1 || len(tout.Salles) != 1 || len(tout.TypesConsultation) != 1 || len(tout.Organismes) != 1 {
		t.Fatalf("paramétrage : %+v", tout)
	}
	if tc := tout.TypesConsultation[0]; tc.Actif || tc.Prix != 20000 {
		t.Fatalf("type de consultation : %+v", tc)
	}
}

func TestMarqueSite(t *testing.T) {
	db := nouvelleClinique(t)
	if m, err := MarqueSite(db); err != nil || m != "" {
		t.Fatalf("marque au départ : %q %v", m, err)
	}
	if err := DefinirMarqueSite(db, " ts2 "); err != nil {
		t.Fatal(err)
	}
	c, _ := LireCoordonnees(db)
	if c.MarqueSite != "TS2" {
		t.Fatalf("marque lue : %q", c.MarqueSite)
	}
	for _, mauvaise := range []string{"T", "1TS", "TS 1", "TS-1", "ABCDEF", "KM", "km"} {
		saisie(t, DefinirMarqueSite(db, mauvaise))
	}
	if AvecMarque("TS2", "L26-") != "TS2-L26-" || AvecMarque("", "H26-") != "H26-" {
		t.Fatal("AvecMarque")
	}
}
