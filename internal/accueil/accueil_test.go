package accueil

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
	db                    *sql.DB
	medecin, autre        int64
	service, salle, type_ int64
	josephine, pierre     int64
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
	k.autre = ok(auth.CreerUtilisateur(k.db, "dr.ilunga", "Dr Ilunga", roles.Medecin, "essai2026"))
	k.service = ok(parametres.EnregistrerService(k.db, parametres.Service{Nom: "Médecine générale", Actif: true}))
	k.salle = ok(parametres.EnregistrerSalle(k.db, parametres.Salle{Nom: "Cabinet 1", ServiceID: &k.service, Actif: true}))
	k.type_ = ok(parametres.EnregistrerTypeConsultation(k.db, parametres.TypeConsultation{Nom: "Consultation générale", Prix: 15000, Actif: true}))
	p, err := patients.Creer(k.db, patients.Identite{Nom: "Mbuyi", Prenom: "Joséphine", Sexe: "F", DateNaissance: "1988-04-12"}, "accueil", false)
	k.josephine = ok(p.ID, err)
	p, err = patients.Creer(k.db, patients.Identite{Nom: "Kasongo", Prenom: "Pierre", Sexe: "M"}, "accueil", false)
	k.pierre = ok(p.ID, err)
	return k
}

func saisie(t *testing.T, err error, extrait string) {
	t.Helper()
	var e ErreurSaisie
	if !errors.As(err, &e) || !strings.Contains(string(e), extrait) {
		t.Fatalf("attendu une erreur contenant %q, obtenu %v", extrait, err)
	}
}

func TestRendezVousEtConflits(t *testing.T) {
	k := preparer(t)
	rdv := NouveauRendezVous{PatientID: k.josephine, Debut: "2026-10-21T10:00", Duree: 30,
		Orientation: Orientation{MedecinID: &k.medecin, SalleID: &k.salle, TypeConsultationID: &k.type_}, Motif: "  contrôle   tension "}
	id, err := PrendreRendezVous(k.db, rdv, "accueil")
	if err != nil {
		t.Fatal(err)
	}
	// Même médecin à 10 h 15 : refusé. À 10 h 30 : la place est libre.
	autre := NouveauRendezVous{PatientID: k.pierre, Debut: "2026-10-21T10:15", Orientation: Orientation{MedecinID: &k.medecin}}
	_, err = PrendreRendezVous(k.db, autre, "accueil")
	saisie(t, err, "Ce médecin a déjà un rendez-vous à 10:00")
	autre.Debut = "2026-10-21T10:30"
	if _, err := PrendreRendezVous(k.db, autre, "accueil"); err != nil {
		t.Fatal(err)
	}
	// Autre médecin mais même salle : refusé.
	salle := NouveauRendezVous{PatientID: k.pierre, Debut: "2026-10-21T10:10",
		Orientation: Orientation{MedecinID: &k.autre, SalleID: &k.salle}}
	_, err = PrendreRendezVous(k.db, salle, "accueil")
	saisie(t, err, "Cette salle est déjà prise")
	// Date passée, sans orientation : refusés.
	_, err = PrendreRendezVous(k.db, NouveauRendezVous{PatientID: k.pierre, Debut: "2026-10-19T10:00",
		Orientation: Orientation{MedecinID: &k.autre}}, "accueil")
	saisie(t, err, "déjà passée")
	_, err = PrendreRendezVous(k.db, NouveauRendezVous{PatientID: k.pierre, Debut: "2026-10-22T10:00"}, "accueil")
	saisie(t, err, "médecin ou un service")

	l, err := Agenda(k.db, "2026-10-21", Orientation{MedecinID: &k.medecin})
	if err != nil || len(l) != 2 {
		t.Fatalf("agenda : %v %v", l, err)
	}
	r := l[0]
	if r.ID != id || r.Motif != "contrôle tension" || r.Medecin != "Dr Tshibanda" || r.Salle != "Cabinet 1" ||
		r.Patient.NomComplet != "MBUYI Joséphine" || r.Patient.Age != 38 {
		t.Fatalf("rendez-vous lu : %+v", r)
	}
	// Annulé, le créneau se libère.
	if err := ChangerStatutRendezVous(k.db, id, "annule", "accueil"); err != nil {
		t.Fatal(err)
	}
	if _, err := PrendreRendezVous(k.db, salle, "accueil"); err != nil {
		t.Fatalf("créneau libéré : %v", err)
	}
	// Le rétablir maintenant créerait un conflit de salle.
	saisie(t, ChangerStatutRendezVous(k.db, id, "prevu", "accueil"), "salle est déjà prise")
}

func TestFileDuJour(t *testing.T) {
	k := preparer(t)
	// Joséphine a rendez-vous ce matin ; elle arrive et reprend l'orientation du rendez-vous.
	rdv, err := PrendreRendezVous(k.db, NouveauRendezVous{PatientID: k.josephine, Debut: "2026-10-20T09:30",
		Orientation: Orientation{MedecinID: &k.medecin, TypeConsultationID: &k.type_}, Motif: "Fièvre"}, "accueil")
	if err != nil {
		t.Fatal(err)
	}
	p1, err := EnregistrerArrivee(k.db, Arrivee{PatientID: k.josephine, RendezVousID: &rdv}, "accueil")
	if err != nil {
		t.Fatal(err)
	}
	if p1.Numero != 1 || p1.Medecin != "Dr Tshibanda" || p1.Prix != 15000 || p1.Motif != "Fièvre" || p1.Statut != "attente" {
		t.Fatalf("arrivée : %+v", p1)
	}
	if r, _ := LireRendezVous(k.db, rdv); r.Statut != "arrive" {
		t.Fatalf("rendez-vous après arrivée : %s", r.Statut)
	}
	// Pas deux fois dans la file.
	_, err = EnregistrerArrivee(k.db, Arrivee{PatientID: k.josephine, Orientation: Orientation{ServiceID: &k.service}}, "accueil")
	saisie(t, err, "déjà dans la file")
	// Pierre arrive sans rendez-vous, orienté vers le service.
	p2, err := EnregistrerArrivee(k.db, Arrivee{PatientID: k.pierre, Orientation: Orientation{ServiceID: &k.service}}, "accueil")
	if err != nil || p2.Numero != 2 || p2.Prix != 0 {
		t.Fatalf("arrivée sans rendez-vous : %+v %v", p2, err)
	}
	// Réorienté vers un médecin avec un type de consultation : le prix suit.
	if err := Reorienter(k.db, p2.ID, Orientation{MedecinID: &k.autre, TypeConsultationID: &k.type_}); err != nil {
		t.Fatal(err)
	}
	// Le parcours : attente → consultation → sorti ; on ne revient pas en arrière.
	saisie(t, ChangerStatut(k.db, p1.ID, "sorti"), "pas possible")
	for _, s := range []string{"consultation", "attente", "consultation", "sorti"} {
		if err := ChangerStatut(k.db, p1.ID, s); err != nil {
			t.Fatalf("%s : %v", s, err)
		}
	}
	saisie(t, ChangerStatut(k.db, p1.ID, "consultation"), "terminé")
	saisie(t, Reorienter(k.db, p1.ID, Orientation{ServiceID: &k.service}), "attend encore")
	if err := ChangerStatut(k.db, p2.ID, "parti"); err != nil {
		t.Fatal(err)
	}
	file, err := File(k.db, Aujourdhui())
	if err != nil || len(file) != 2 {
		t.Fatalf("file : %v %v", file, err)
	}
	if file[0].Statut != "sorti" || file[0].AppeleLe == nil || file[0].SortiLe == nil ||
		file[1].Statut != "parti" || file[1].Medecin != "Dr Ilunga" || file[1].Prix != 15000 {
		t.Fatalf("file en fin de journée : %+v", file)
	}
	// Sortie, Joséphine peut revenir le même jour.
	if _, err := EnregistrerArrivee(k.db, Arrivee{PatientID: k.josephine, Orientation: Orientation{ServiceID: &k.service}}, "accueil"); err != nil {
		t.Fatalf("deuxième venue : %v", err)
	}
}

func TestArriveeRefusee(t *testing.T) {
	k := preparer(t)
	// Rendez-vous de demain : pas d'arrivée aujourd'hui.
	demain, _ := PrendreRendezVous(k.db, NouveauRendezVous{PatientID: k.josephine, Debut: "2026-10-21T09:00",
		Orientation: Orientation{MedecinID: &k.medecin}}, "accueil")
	_, err := EnregistrerArrivee(k.db, Arrivee{PatientID: k.josephine, RendezVousID: &demain}, "accueil")
	saisie(t, err, "prévu aujourd'hui")
	// Rendez-vous de Joséphine utilisé pour Pierre.
	_, err = EnregistrerArrivee(k.db, Arrivee{PatientID: k.pierre, RendezVousID: &demain}, "accueil")
	saisie(t, err, "pas celui de ce patient")
	// Dossier désactivé.
	if err := patients.DefinirActif(k.db, k.pierre, false); err != nil {
		t.Fatal(err)
	}
	_, err = EnregistrerArrivee(k.db, Arrivee{PatientID: k.pierre, Orientation: Orientation{ServiceID: &k.service}}, "accueil")
	saisie(t, err, "désactivé")
	// Un compte qui n'est pas médecin ne peut pas recevoir de patients.
	inf, _ := auth.CreerUtilisateur(k.db, "inf", "Infirmier", roles.Infirmier, "essai2026")
	_, err = EnregistrerArrivee(k.db, Arrivee{PatientID: k.josephine, Orientation: Orientation{MedecinID: &inf}}, "accueil")
	saisie(t, err, "Choisissez un médecin")
}
