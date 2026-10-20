package consultations

import (
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/accueil"
	"github.com/christiankass/kassmedical-plus/internal/auth"
	"github.com/christiankass/kassmedical-plus/internal/clinique"
	"github.com/christiankass/kassmedical-plus/internal/parametres"
	"github.com/christiankass/kassmedical-plus/internal/patients"
	"github.com/christiankass/kassmedical-plus/internal/roles"
)

type clinique_ struct {
	db                    *sql.DB
	medecin, autre, infir int64
	josephine             int64
}

func preparer(t *testing.T) clinique_ {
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
	ok := func(id int64, err error) int64 {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	k := clinique_{db: c.DB}
	k.medecin = ok(auth.CreerUtilisateur(k.db, "dr.tshibanda", "Dr Tshibanda", roles.Medecin, "essai2026"))
	k.autre = ok(auth.CreerUtilisateur(k.db, "dr.ilunga", "Dr Ilunga", roles.Medecin, "essai2026"))
	k.infir = ok(auth.CreerUtilisateur(k.db, "inf.mukendi", "Mukendi", roles.Infirmier, "essai2026"))
	p, err := patients.Creer(k.db, patients.Identite{Nom: "Mbuyi", Prenom: "Joséphine", Sexe: "F", DateNaissance: "1988-04-12"}, "accueil", false)
	k.josephine = ok(p.ID, err)
	return k
}

func saisie(t *testing.T, err error) {
	t.Helper()
	var e ErreurSaisie
	if !errors.As(err, &e) {
		t.Fatalf("erreur de saisie attendue, obtenu %v", err)
	}
}

func TestCIM10(t *testing.T) {
	l := ChercherCIM10("palu", 20)
	if len(l) < 3 || l[0].Code[0] != 'B' {
		t.Fatalf("paludisme : %v", l)
	}
	if l := ChercherCIM10("b50", 20); len(l) == 0 || l[0].Code != "B50" {
		t.Fatalf("par code : %v", l)
	}
	if l := ChercherCIM10("hypertension arterielle", 20); len(l) != 1 || l[0].Code != "I10" {
		t.Fatalf("sans accents, plusieurs mots : %v", l)
	}
	if l := ChercherCIM10("a", 5); len(l) != 5 {
		t.Fatalf("limite : %d", len(l))
	}
	vus := map[string]bool{}
	for _, c := range cim10 {
		if vus[c.Code] {
			t.Errorf("code en double : %s", c.Code)
		}
		vus[c.Code] = true
	}
	for _, l := range [][]Examen{catalogue.Labo, catalogue.Imagerie} {
		for _, e := range l {
			if vus["ex:"+e.Code] {
				t.Errorf("examen en double : %s", e.Code)
			}
			vus["ex:"+e.Code] = true
		}
	}
}

func TestConsultationComplete(t *testing.T) {
	k := preparer(t)
	db := k.db

	// Le patient arrive et attend son tour.
	srv, _ := parametres.EnregistrerService(db, parametres.Service{Nom: "Médecine générale", Actif: true})
	p, err := accueil.EnregistrerArrivee(db, accueil.Arrivee{PatientID: k.josephine, Motif: "Fièvre depuis 3 jours",
		Orientation: accueil.Orientation{MedecinID: &k.medecin, ServiceID: &srv}}, "accueil")
	if err != nil {
		t.Fatal(err)
	}

	// Le médecin l'appelle : le passage passe « en consultation » et le
	// motif de l'accueil devient la plainte.
	c, cree, err := Commencer(db, k.josephine, &p.ID, k.medecin)
	if err != nil || !cree {
		t.Fatal(cree, err)
	}
	if c.Plainte != "Fièvre depuis 3 jours" || c.Statut != "ouverte" || c.Patient.NomComplet == "" {
		t.Fatalf("%+v", c)
	}
	if p, _ := accueil.LirePassage(db, p.ID); p.Statut != "consultation" {
		t.Fatalf("passage : %s", p.Statut)
	}
	// Recommencer renvoie la même consultation.
	c2, cree, err := Commencer(db, k.josephine, nil, k.medecin)
	if err != nil || cree || c2.ID != c.ID {
		t.Fatal(c2.ID, cree, err)
	}

	// Écrire.
	s := Sections{Plainte: "Fièvre, céphalées", ExamenPhysique: "T 39,2 °C, pas de raideur de nuque", Conduite: "TDR puis traitement"}
	if err := Enregistrer(db, c.ID, k.medecin, s); err != nil {
		t.Fatal(err)
	}
	if err := Enregistrer(db, c.ID, k.autre, s); !errors.Is(err, ErrPasAuteur) {
		t.Fatalf("un confrère ne peut pas écrire : %v", err)
	}

	// Diagnostics : le libellé officiel remplace celui envoyé ; le
	// premier devient principal.
	err = DefinirDiagnostics(db, c.ID, k.medecin, []Diagnostic{{Code: "b50.9", Libelle: "palu"}, {Libelle: "Suspicion de typhoïde"}})
	if err != nil {
		t.Fatal(err)
	}
	saisie(t, DefinirDiagnostics(db, c.ID, k.medecin, []Diagnostic{{Code: "ZZZ"}}))
	saisie(t, DefinirDiagnostics(db, c.ID, k.medecin, []Diagnostic{{Libelle: "x"}, {Libelle: " X "}}))

	// Examens.
	e, err := DemanderExamen(db, c.ID, k.medecin, NouvelleDemande{Type: "labo", Code: "GE", Urgent: true}, "dr.tshibanda")
	if err != nil || e.Famille != "Parasitologie" {
		t.Fatal(e, err)
	}
	_, err = DemanderExamen(db, c.ID, k.medecin, NouvelleDemande{Type: "labo", Code: "GE"}, "dr.tshibanda")
	saisie(t, err)
	_, err = DemanderExamen(db, c.ID, k.medecin, NouvelleDemande{Type: "imagerie", Libelle: "Échographie du genou"}, "dr.tshibanda")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := AnnulerExamen(db, c.ID, k.medecin, e.ID); err != nil {
		t.Fatal(err)
	}
	// Réannuler est refusé ; un examen annulé peut être redemandé.
	_, err = AnnulerExamen(db, c.ID, k.medecin, e.ID)
	saisie(t, err)
	if _, err := DemanderExamen(db, c.ID, k.medecin, NouvelleDemande{Type: "labo", Code: "GE"}, "dr.tshibanda"); err != nil {
		t.Fatal(err)
	}

	// Avis.
	_, err = DemanderAvis(db, c.ID, k.medecin, k.medecin, "?")
	saisie(t, err)
	_, err = DemanderAvis(db, c.ID, k.medecin, k.infir, "?")
	saisie(t, err)
	a, err := DemanderAvis(db, c.ID, k.medecin, k.autre, "Faut-il hospitaliser ?")
	if err != nil {
		t.Fatal(err)
	}
	if l, _ := AvisRecus(db, k.autre); len(l) != 1 || l[0].Patient.ID != k.josephine {
		t.Fatalf("avis reçus : %+v", l)
	}
	if _, err := RepondreAvis(db, a.ID, k.medecin, "oui"); !errors.Is(err, ErrPasAuteur) {
		t.Fatalf("seul le confrère sollicité répond : %v", err)
	}
	if a, err = RepondreAvis(db, a.ID, k.autre, "Non, traitement ambulatoire."); err != nil || a.ReponduLe == nil {
		t.Fatal(a, err)
	}
	_, err = RepondreAvis(db, a.ID, k.autre, "encore")
	saisie(t, err)

	c, _ = Lire(db, c.ID)
	if len(c.Diagnostics) != 2 || c.Diagnostics[0].Libelle != "Paludisme à P. falciparum, sans précision" ||
		!c.Diagnostics[0].Principal || c.Diagnostics[1].Principal {
		t.Fatalf("diagnostics : %+v", c.Diagnostics)
	}
	if len(c.Examens) != 3 || c.Examens[0].Statut != "annule" || len(c.Avis) != 1 {
		t.Fatalf("examens %+v avis %+v", c.Examens, c.Avis)
	}

	// Clôture : le patient sort de la file ; plus rien ne change.
	if err := Cloturer(db, c.ID, k.medecin, true); err != nil {
		t.Fatal(err)
	}
	if p, _ := accueil.LirePassage(db, p.ID); p.Statut != "sorti" {
		t.Fatalf("passage : %s", p.Statut)
	}
	saisie(t, Enregistrer(db, c.ID, k.medecin, s))
	saisie(t, DefinirDiagnostics(db, c.ID, k.medecin, nil))
	saisie(t, Cloturer(db, c.ID, k.medecin, true))
	// Un avis reste possible après la clôture.
	if _, err := DemanderAvis(db, c.ID, k.medecin, k.autre, "Et la suite ?"); err != nil {
		t.Fatal(err)
	}

	l, _ := DuPatient(db, k.josephine)
	if len(l) != 1 || l[0].Code != "B50.9" || l[0].Statut != "cloturee" {
		t.Fatalf("du patient : %+v", l)
	}
	if l, _ := DuMedecin(db, k.medecin, time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)); len(l) != 1 {
		t.Fatalf("du médecin : %+v", l)
	}
	// Une nouvelle consultation peut ensuite être ouverte.
	if _, cree, err := Commencer(db, k.josephine, nil, k.medecin); err != nil || !cree {
		t.Fatal(cree, err)
	}
}

func TestClotureSansDiagnostic(t *testing.T) {
	k := preparer(t)
	c, _, err := Commencer(k.db, k.josephine, nil, k.medecin)
	if err != nil {
		t.Fatal(err)
	}
	saisie(t, Cloturer(k.db, c.ID, k.medecin, false))
	if err := Cloturer(k.db, c.ID, k.autre, false); !errors.Is(err, ErrPasAuteur) {
		t.Fatal(err)
	}
	if _, _, err := Commencer(k.db, 9999, nil, k.medecin); err == nil {
		t.Fatal("patient inconnu accepté")
	}
}

func TestAbreviations(t *testing.T) {
	for q, code := range map[string]string{"HTA": "I10", "avc": "I63", "ivu": "N39.0", "dt2": "E11"} {
		l := ChercherCIM10(q, 20)
		trouve := false
		for _, c := range l {
			trouve = trouve || c.Code == code
		}
		if !trouve {
			t.Errorf("%s : %s absent de %v", q, code, l)
		}
	}
}
