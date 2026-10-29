package statistiques

import (
	"testing"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/auth"
	"github.com/christiankass/kassmedical-plus/internal/clinique"
	"github.com/christiankass/kassmedical-plus/internal/roles"
)

// utc donne l'horodatage UTC d'une heure locale d'octobre (ou d'un autre mois).
func utc(mois time.Month, jour, heure int) string {
	return time.Date(2026, mois, jour, heure, 0, 0, 0, time.Local).UTC().Format(time.RFC3339)
}

func TestTableau(t *testing.T) {
	maintenant = func() time.Time { return time.Date(2026, 10, 20, 15, 0, 0, 0, time.Local) }
	t.Cleanup(func() { maintenant = time.Now })
	reg, err := clinique.NouveauRegistre(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(reg.Fermer)
	c, err := reg.Creer("test", "Clinique Test")
	if err != nil {
		t.Fatal(err)
	}
	db := c.DB
	medecin, err := auth.CreerUtilisateur(db, "dr.tshibanda", "Dr Tshibanda", roles.Medecin, "essai2026")
	if err != nil {
		t.Fatal(err)
	}
	caissier, err := auth.CreerUtilisateur(db, "caisse", "Caissier", roles.Caissier, "essai2026")
	if err != nil {
		t.Fatal(err)
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("%s : %v", q, err)
		}
	}
	exec(`INSERT INTO patients (id, numero, nom, sexe, cree_le, cree_par, modifie_le) VALUES
		(1, 'KM-1', 'MBUYI', 'F', ?, 'a', ?), (2, 'KM-2', 'KASONGO', 'M', ?, 'a', ?)`,
		utc(9, 10, 9), utc(9, 10, 9), utc(10, 20, 9), utc(10, 20, 9))
	exec(`INSERT INTO passages (jour, numero, patient_id, arrive_le, cree_par, statut) VALUES
		('2026-10-20', 1, 1, ?, 'a', 'sorti'), ('2026-10-20', 2, 2, ?, 'a', 'parti'), ('2026-10-05', 1, 1, ?, 'a', 'sorti')`,
		utc(10, 20, 8), utc(10, 20, 8), utc(10, 5, 8))

	// Consultations : deux aujourd'hui, une le 5, une le mois dernier.
	for i, le := range []string{utc(10, 20, 9), utc(10, 20, 10), utc(10, 5, 9), utc(9, 28, 9)} {
		exec(`INSERT INTO consultations (id, patient_id, medecin_id, commence_le, modifie_le) VALUES (?, 1, ?, ?, ?)`, i+1, medecin, le, le)
	}
	exec(`INSERT INTO diagnostics (consultation_id, code, libelle, principal, ordre) VALUES
		(1, 'B54', 'Paludisme', 1, 1), (1, 'D64.9', 'Anémie', 0, 2), (2, 'b54', 'Paludisme', 1, 1),
		(3, 'I10', 'Hypertension essentielle', 1, 1), (4, 'J06.9', 'Infection respiratoire', 1, 1)`)

	// Factures : une payée, une partielle, une annulée et une pro forma.
	exec(`INSERT INTO factures (id, numero, patient_id, total, remise, part_organisme, part_patient, paye, statut, cree_le, cree_par) VALUES
		(1, 'F26-0001', 1, 60000, 5000, 0, 55000, 55000, 'payee', ?, 'c'),
		(2, 'F26-0002', 1, 40000, 0, 20000, 20000, 5000, 'partielle', ?, 'c'),
		(3, 'F26-0003', 1, 99000, 0, 0, 99000, 0, 'annulee', ?, 'c'),
		(4, 'P26-0001', 1, 77000, 0, 0, 77000, 0, 'pro_forma', ?, 'c')`, utc(10, 20, 11), utc(10, 3, 11), utc(10, 4, 11), utc(10, 4, 11))
	exec(`INSERT INTO lignes_facture (facture_id, source, libelle, quantite, prix_unitaire, ordre) VALUES
		(1, 'consultation', 'Consultation', 1, 20000, 1), (1, 'examen', 'Goutte épaisse', 2, 20000, 2),
		(2, 'sejour', 'Lit MI-1', 2, 20000, 1), (3, 'acte', 'Pansement', 1, 99000, 1), (4, 'acte', 'Pansement', 1, 77000, 1)`)
	exec(`INSERT INTO paiements (facture_id, numero, montant, mode, monnaie, recu, le, caissier_id, par) VALUES
		(1, 'R26-0001', 55000, 'especes', 'CDF', 5500000, ?, ?, 'c'),
		(1, 'R26-0002', -10000, 'especes', 'CDF', 1000000, ?, ?, 'c'),
		(2, 'R26-0003', 5000, 'especes', 'CDF', 500000, ?, ?, 'c'),
		(2, 'R26-0004', 7000, 'especes', 'CDF', 700000, ?, ?, 'c')`,
		utc(10, 20, 11), caissier, utc(10, 20, 12), caissier, utc(10, 3, 11), caissier, utc(9, 30, 11), caissier)

	// Lits : un séjour en cours depuis le 18, un autre du 29 septembre au 2 octobre.
	exec(`INSERT INTO services (id, nom, cree_le) VALUES (1, 'Médecine interne', ?)`, utc(9, 1, 8))
	exec(`INSERT INTO lits (id, nom, service_id, statut, statut_le, cree_le) VALUES
		(1, 'MI-1', 1, 'occupe', ?, ?), (2, 'MI-2', 1, 'libre', ?, ?), (3, 'MI-3', 1, 'libre', ?, ?)`,
		utc(9, 1, 8), utc(9, 1, 8), utc(9, 1, 8), utc(9, 1, 8), utc(9, 1, 8), utc(9, 1, 8))
	exec(`UPDATE lits SET actif = 0 WHERE id = 3`)
	exec(`INSERT INTO sejours (numero, patient_id, lit_id, service_id, medecin_id, statut, admis_le, admis_par, sorti_le) VALUES
		('H26-0001', 1, 1, 1, ?, 'en_cours', ?, 'm', NULL), ('H26-0002', 2, 2, 1, ?, 'sorti', ?, 'm', ?)`,
		medecin, utc(10, 18, 10), medecin, utc(9, 29, 10), utc(10, 2, 10))

	// Un produit sans stock.
	exec(`INSERT INTO produits (code, nom, stock_securite, cree_le, modifie_le) VALUES ('ART', 'Artésunate', 10, ?, ?)`, utc(9, 1, 8), utc(9, 1, 8))

	tb, err := Lire(db, "")
	if err != nil {
		t.Fatal(err)
	}
	if tb.Mois != "2026-10" || !tb.EnCours {
		t.Fatalf("mois : %+v", tb)
	}
	if a := tb.Aujourdhui; a.Consultations != 2 || a.Patients != 1 || a.Encaisse != 45000 || a.Admissions != 0 {
		t.Fatalf("aujourd'hui : %+v", a)
	}
	co := tb.Consultations
	if co.Total != 3 || co.MoisPrecedent != 1 || len(co.ParJour) != 20 || co.ParJour[19].Valeur != 2 || co.ParJour[4].Valeur != 1 {
		t.Fatalf("consultations : %+v", co)
	}
	if len(co.ParMedecin) != 1 || co.ParMedecin[0].Nombre != 3 {
		t.Fatalf("par médecin : %+v", co.ParMedecin)
	}
	if p := tb.Patients; p.Passages != 2 || p.Nouveaux != 1 {
		t.Fatalf("patients : %+v", p)
	}
	l := tb.Lits
	// Journées : 18, 19 et 20 octobre, puis 1er et 2 octobre ; 2 lits sur 20 jours.
	if l.Actifs != 2 || l.Occupes != 1 || l.Taux != 50 || l.TauxMois != 13 || l.Admissions != 1 || l.Sorties != 1 || l.DureeMoyenne != 4 {
		t.Fatalf("lits : %+v", l)
	}
	r := tb.Recettes
	if r.Encaisse != 50000 || r.MoisPrecedent != 7000 || r.ParJour[19].Valeur != 45000 || r.ParJour[2].Valeur != 5000 {
		t.Fatalf("encaissé : %+v", r)
	}
	if r.Facture != 95000 || r.Remises != 5000 || r.PartOrganismes != 20000 || r.ResteAPayer != 15000 {
		t.Fatalf("facturé : %+v", r)
	}
	if len(r.ParSource) != 3 || r.ParSource[0].Source != "consultation" || r.ParSource[1].Montant != 40000 || r.ParSource[2].Source != "sejour" {
		t.Fatalf("par source : %+v", r.ParSource)
	}
	d := tb.Diagnostics
	if len(d) != 2 || d[0].Nombre != 2 || d[0].Libelle != "Paludisme" || d[1].Code != "I10" {
		t.Fatalf("diagnostics : %+v", d)
	}
	if len(tb.Stock.Ruptures) != 1 || tb.Stock.Ruptures[0].Type != "rupture" {
		t.Fatalf("stock : %+v", tb.Stock)
	}

	// Le mois dernier, mois fini.
	tb, err = Lire(db, "2026-09")
	if err != nil {
		t.Fatal(err)
	}
	if tb.EnCours || tb.Consultations.Total != 1 || len(tb.Consultations.ParJour) != 30 || tb.Recettes.Encaisse != 7000 || tb.Diagnostics[0].Code != "J06.9" {
		t.Fatalf("septembre : %+v", tb)
	}
	if _, err := Lire(db, "2026-12"); err == nil {
		t.Fatal("un mois à venir est refusé")
	}
	if _, err := Lire(db, "octobre"); err == nil {
		t.Fatal("un mois mal écrit est refusé")
	}
}

// Le total du groupe : les montants ne s'additionnent que dans une même
// monnaie ; l'occupation est pondérée par le nombre de lits.
func TestAdditionner(t *testing.T) {
	a := &Resume{Monnaie: "USD", Consultations: 10, Encaisse: 500, LitsActifs: 30, TauxLits: 50}
	b := &Resume{Monnaie: "USD", Consultations: 4, Encaisse: 100, LitsActifs: 10, TauxLits: 90}
	s := Additionner("2026-10", []*Resume{a, b})
	if s.Consultations != 14 || s.Encaisse != 600 || s.Monnaie != "USD" || s.LitsActifs != 40 || s.TauxLits != 60 {
		t.Fatalf("même monnaie : %+v", s)
	}
	b.Monnaie = "CDF"
	s = Additionner("2026-10", []*Resume{a, b})
	if s.Consultations != 14 || s.Encaisse != 0 || s.Monnaie != "" {
		t.Fatalf("monnaies différentes : %+v", s)
	}
}
