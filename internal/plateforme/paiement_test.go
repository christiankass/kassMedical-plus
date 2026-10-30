package plateforme

import (
	"testing"
	"time"
)

func TestProlonger(t *testing.T) {
	maintenant := time.Date(2026, 10, 30, 15, 0, 0, 0, time.Local)
	cas := []struct {
		fin  string
		mois int
		veut string
	}{
		{"", 1, "2026-11-29"},            // jamais payé : à partir d'aujourd'hui
		{"2026-10-31", 1, "2026-11-30"},  // encore en cours : à partir du lendemain
		{"2026-10-30", 3, "2027-01-30"},  // dernier jour aujourd'hui
		{"2026-09-15", 12, "2027-10-29"}, // terminé : à partir d'aujourd'hui
		{"2026-12-31", 6, "2027-06-30"},
	}
	for _, c := range cas {
		if got := Prolonger(c.fin, c.mois, maintenant); got != c.veut {
			t.Errorf("Prolonger(%q, %d) = %s, veut %s", c.fin, c.mois, got, c.veut)
		}
	}
}

func TestDefinirTarif(t *testing.T) {
	p, err := Ouvrir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer p.Fermer()
	if _, err := p.CreerAbonnement("sg2026", "Clinique Sainte-Grâce"); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		prix         int64
		devise, date string
	}{{-1, "USD", ""}, {50, "GBP", ""}, {50, "USD", "30/10/2026"}} {
		if err := p.DefinirTarif("sg2026", c.prix, c.devise, c.date); err == nil {
			t.Errorf("accepté : %+v", c)
		}
	}
	if err := p.DefinirTarif("inconnue", 50, "USD", ""); err != ErrAbonnement {
		t.Fatalf("clinique inconnue : %v", err)
	}
	if err := p.DefinirTarif("sg2026", 50, "USD", "2026-11-30"); err != nil {
		t.Fatal(err)
	}
	a, _ := p.LireAbonnement("sg2026")
	e := p.Etat(a)
	if e.Prix != 50 || e.Devise != "USD" || e.PayeJusqua != "2026-11-30" || e.Paiement {
		t.Fatalf("état sans compte de paiement : %+v", e)
	}
}
