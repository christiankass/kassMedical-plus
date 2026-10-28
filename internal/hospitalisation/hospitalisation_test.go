package hospitalisation

import (
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/auth"
	"github.com/christiankass/kassmedical-plus/internal/clinique"
	"github.com/christiankass/kassmedical-plus/internal/parametres"
	"github.com/christiankass/kassmedical-plus/internal/patients"
	"github.com/christiankass/kassmedical-plus/internal/roles"
)

// Le 20 octobre 2026 à 9 h, heure de la clinique.
var neufHeures = time.Date(2026, 10, 20, 9, 0, 0, 0, time.Local)

type clinique_ struct {
	db                  *sql.DB
	medecin, infirmier  int64
	medecine, maternite int64
	lit1, lit2, mat1    int64
	josephine, pierre   int64
}

func preparer(t *testing.T) clinique_ {
	t.Helper()
	maintenant = func() time.Time { return neufHeures }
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
	var k clinique_
	k.db = c.DB
	ok := func(id int64, err error) int64 {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	k.medecin = ok(auth.CreerUtilisateur(k.db, "dr.tshibanda", "Dr Tshibanda", roles.Medecin, "essai2026"))
	k.infirmier = ok(auth.CreerUtilisateur(k.db, "inf.mwamba", "Mwamba", roles.Infirmier, "essai2026"))
	k.medecine = ok(parametres.EnregistrerService(k.db, parametres.Service{Nom: "Médecine interne", Actif: true}))
	k.maternite = ok(parametres.EnregistrerService(k.db, parametres.Service{Nom: "Maternité", Actif: true}))
	k.lit1 = ok(parametres.EnregistrerLit(k.db, parametres.Lit{Nom: "MI-1", Chambre: "Chambre 1", ServiceID: &k.medecine, PrixJour: 20000, Actif: true}))
	k.lit2 = ok(parametres.EnregistrerLit(k.db, parametres.Lit{Nom: "MI-2", Chambre: "Chambre 1", ServiceID: &k.medecine, PrixJour: 20000, Actif: true}))
	k.mat1 = ok(parametres.EnregistrerLit(k.db, parametres.Lit{Nom: "MAT-1", Chambre: "Salle commune", ServiceID: &k.maternite, Actif: true}))
	p, err := patients.Creer(k.db, patients.Identite{Nom: "Mbuyi", Prenom: "Joséphine", Sexe: "F", DateNaissance: "1988-04-12"}, "accueil", false)
	k.josephine = ok(p.ID, err)
	p, err = patients.Creer(k.db, patients.Identite{Nom: "Kasongo", Prenom: "Pierre", Sexe: "M"}, "accueil", false)
	k.pierre = ok(p.ID, err)
	return k
}

func statutLit(t *testing.T, db *sql.DB, id int64) string {
	t.Helper()
	l, err := lireLit(db, id)
	if err != nil {
		t.Fatal(err)
	}
	return l.Statut
}

func saisie(t *testing.T, err error, contient string) {
	t.Helper()
	var e ErreurSaisie
	if !errors.As(err, &e) || !strings.Contains(err.Error(), contient) {
		t.Fatalf("erreur attendue contenant %q, obtenu %v", contient, err)
	}
}

func TestParcoursComplet(t *testing.T) {
	k := preparer(t)
	s, err := Admettre(k.db, Admission{PatientID: k.josephine, LitID: k.lit1, MedecinID: k.medecin, Motif: " Paludisme  grave "}, "dr.tshibanda")
	if err != nil {
		t.Fatal(err)
	}
	if s.Numero != "H26-0001" || s.Motif != "Paludisme grave" || s.Service != "Médecine interne" || s.Jours != 1 {
		t.Fatalf("séjour inattendu : %+v", s)
	}
	if statutLit(t, k.db, k.lit1) != "occupe" {
		t.Fatal("le lit devrait être occupé")
	}

	// Deux jours plus tard, transfert en maternité.
	maintenant = func() time.Time { return neufHeures.Add(48 * time.Hour) }
	s, err = Transferer(k.db, s.ID, k.mat1, "Grossesse découverte", "dr.tshibanda")
	if err != nil {
		t.Fatal(err)
	}
	if s.Lit != "MAT-1" || s.Service != "Maternité" || s.Jours != 3 {
		t.Fatalf("transfert inattendu : %+v", s)
	}
	if statutLit(t, k.db, k.lit1) != "nettoyage" || statutLit(t, k.db, k.mat1) != "occupe" {
		t.Fatal("l'ancien lit devrait être en nettoyage et le nouveau occupé")
	}

	s, err = Sortie(k.db, s.ID, "gueri", "Revoir dans 7 jours", "dr.tshibanda")
	if err != nil {
		t.Fatal(err)
	}
	if s.Statut != "sorti" || s.ModeSortie != "gueri" || s.SortiLe == nil {
		t.Fatalf("sortie inattendue : %+v", s)
	}
	if statutLit(t, k.db, k.mat1) != "nettoyage" {
		t.Fatal("le lit devrait être en nettoyage après la sortie")
	}
	p, err := Parcours(k.db, s.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(p) != 2 || p[0].Lit != "MI-1" || p[0].Fin == nil || p[1].Lit != "MAT-1" || p[1].Motif != "Grossesse découverte" || p[1].Fin == nil {
		t.Fatalf("parcours inattendu : %+v", p)
	}
	if _, err := Sortie(k.db, s.ID, "gueri", "", "dr.tshibanda"); err == nil {
		t.Fatal("un séjour terminé ne peut pas ressortir")
	}

	// Le lit nettoyé redevient libre ; une nouvelle admission prend le numéro suivant.
	if l, err := ChangerStatutLit(k.db, k.mat1, "libre", ""); err != nil || l.Statut != "libre" {
		t.Fatalf("remise à libre : %v %+v", err, l)
	}
	// Un site qui a une marque la place devant les nouveaux numéros.
	if err := parametres.DefinirMarqueSite(k.db, "TS1"); err != nil {
		t.Fatal(err)
	}
	s2, err := Admettre(k.db, Admission{PatientID: k.josephine, LitID: k.mat1, MedecinID: k.medecin, Motif: "Accouchement"}, "dr.tshibanda")
	if err != nil || s2.Numero != "TS1-H26-0001" {
		t.Fatalf("réadmission : %v %+v", err, s2)
	}
	l, err := SejoursDuPatient(k.db, k.josephine)
	if err != nil || len(l) != 2 || l[0].ID != s2.ID {
		t.Fatalf("séjours du patient : %v %+v", err, l)
	}
}

func TestRefus(t *testing.T) {
	k := preparer(t)
	s, err := Admettre(k.db, Admission{PatientID: k.josephine, LitID: k.lit1, MedecinID: k.medecin, Motif: "Paludisme"}, "dr")
	if err != nil {
		t.Fatal(err)
	}
	_, err = Admettre(k.db, Admission{PatientID: k.pierre, LitID: k.lit1, MedecinID: k.medecin, Motif: "Typhoïde"}, "dr")
	saisie(t, err, "déjà occupé")
	_, err = Admettre(k.db, Admission{PatientID: k.josephine, LitID: k.lit2, MedecinID: k.medecin, Motif: "Paludisme"}, "dr")
	saisie(t, err, "déjà hospitalisé")
	_, err = Admettre(k.db, Admission{PatientID: k.pierre, LitID: k.lit2, MedecinID: k.infirmier, Motif: "Typhoïde"}, "dr")
	saisie(t, err, "médecin responsable")
	_, err = Admettre(k.db, Admission{PatientID: k.pierre, LitID: k.lit2, MedecinID: k.medecin, Motif: "  "}, "dr")
	saisie(t, err, "motif")
	_, err = Transferer(k.db, s.ID, k.lit1, "", "dr")
	saisie(t, err, "déjà dans ce lit")
	_, err = Sortie(k.db, s.ID, "envole", "", "dr")
	saisie(t, err, "mode de sortie")

	// Un lit occupé ne se désactive pas et ne change pas de service.
	_, err = parametres.EnregistrerLit(k.db, parametres.Lit{ID: k.lit1, Nom: "MI-1", ServiceID: &k.medecine, Actif: false})
	saisie(t, err, "occupé")
	_, err = parametres.EnregistrerLit(k.db, parametres.Lit{ID: k.lit1, Nom: "MI-1", ServiceID: &k.maternite, Actif: true})
	saisie(t, err, "occupé")
	_, err = parametres.EnregistrerLit(k.db, parametres.Lit{Nom: "mi-1", ServiceID: &k.medecine, Actif: true})
	saisie(t, err, "déjà ce nom")

	// Un lit en nettoyage n'accueille personne ; un lit désactivé disparaît de la carte.
	if _, err := Sortie(k.db, s.ID, "decede", "", "dr"); err != nil {
		t.Fatal(err)
	}
	_, err = Admettre(k.db, Admission{PatientID: k.pierre, LitID: k.lit1, MedecinID: k.medecin, Motif: "Typhoïde"}, "dr")
	saisie(t, err, "nettoyage")
	if _, err := parametres.EnregistrerLit(k.db, parametres.Lit{ID: k.lit2, Nom: "MI-2", ServiceID: &k.medecine, Actif: false}); err != nil {
		t.Fatal(err)
	}
	carte, err := Carte(k.db)
	if err != nil {
		t.Fatal(err)
	}
	if len(carte) != 2 {
		t.Fatalf("la carte devrait avoir 2 lits actifs, obtenu %d", len(carte))
	}
}

func TestReservation(t *testing.T) {
	k := preparer(t)
	_, err := ChangerStatutLit(k.db, k.lit1, "reserve", "")
	saisie(t, err, "pour qui")
	l, err := ChangerStatutLit(k.db, k.lit1, "reserve", "Mme Kabila, césarienne demain")
	if err != nil || l.Statut != "reserve" || l.Note != "Mme Kabila, césarienne demain" {
		t.Fatalf("réservation : %v %+v", err, l)
	}
	_, err = ChangerStatutLit(k.db, k.lit1, "reserve", "autre")
	saisie(t, err, "pas possible")
	// Le patient attendu arrive : le lit réservé l'accueille.
	s, err := Admettre(k.db, Admission{PatientID: k.josephine, LitID: k.lit1, MedecinID: k.medecin, Motif: "Césarienne"}, "dr")
	if err != nil {
		t.Fatal(err)
	}
	if l, _ := lireLit(k.db, k.lit1); l.Note != "" || l.Statut != "occupe" {
		t.Fatalf("la réservation devrait disparaître à l'admission : %+v", l)
	}
	_, err = ChangerStatutLit(k.db, k.lit1, "libre", "")
	saisie(t, err, "pas possible")

	carte, err := Carte(k.db)
	if err != nil {
		t.Fatal(err)
	}
	var trouve bool
	for _, c := range carte {
		if c.ID == k.lit1 {
			trouve = c.Sejour != nil && c.Sejour.ID == s.ID && c.Sejour.Patient.NomComplet != ""
		}
	}
	if !trouve {
		t.Fatal("la carte devrait montrer le patient dans son lit")
	}
}

func TestJours(t *testing.T) {
	maintenant = func() time.Time { return neufHeures }
	t.Cleanup(func() { maintenant = time.Now })
	admis := neufHeures.Add(-14 * time.Hour).UTC().Format(time.RFC3339) // la veille à 19 h
	if j := jours(admis, nil); j != 2 {
		t.Fatalf("admis hier soir : 2 journées attendues, obtenu %d", j)
	}
	sorti := neufHeures.Add(2 * time.Hour).UTC().Format(time.RFC3339)
	if j := jours(neufHeures.UTC().Format(time.RFC3339), &sorti); j != 1 {
		t.Fatalf("sorti le jour même : 1 journée attendue, obtenu %d", j)
	}
}
