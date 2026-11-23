package medicosoft

import (
	"bytes"
	"compress/zlib"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/clinique"
	"github.com/christiankass/kassmedical-plus/internal/medicosoft/medicosofttest"
	"github.com/christiankass/kassmedical-plus/internal/patients"
)

func cliniqueTest(t *testing.T) *clinique.Clinique {
	t.Helper()
	reg, err := clinique.NouveauRegistre(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(reg.Fermer)
	c, err := reg.Creer("essai1", "Clinique d'essai")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestLire(t *testing.T) {
	s, err := Lire(medicosofttest.Fabriquer(medicosofttest.Exemple("2099-01-01 10:00:00")))
	if err != nil {
		t.Fatal(err)
	}
	if s.Base() != "medicosoft-test" || len(s.Tables) != 19 {
		t.Fatalf("base %q, %d tables", s.Base(), len(s.Tables))
	}
	p := s.Lignes("patient")
	if len(p) != 4 || p[0]["ipp"] != "CPAP23000001" {
		t.Fatalf("patients : %v", p)
	}
	if _, ok := p[0]["fonctions"]; ok {
		t.Fatal("une valeur NULL doit être absente")
	}
	if s.Lignes("inconnue") != nil {
		t.Fatal("table inconnue")
	}
	// Fichier abîmé ou d'un autre genre : refusé sans plantage.
	for _, f := range [][]byte{nil, []byte("pas une sauvegarde"), medicosofttest.Fabriquer(nil)[:20]} {
		if _, err := Lire(f); !errors.Is(err, ErrFichier) {
			t.Fatalf("fichier abîmé : %v", err)
		}
	}
	bon := medicosofttest.Fabriquer(medicosofttest.Exemple("2099-01-01 10:00:00"))
	z, _ := zlib.NewReader(bytes.NewReader(bon))
	var d bytes.Buffer
	d.ReadFrom(z)
	coupe := d.Bytes()[:d.Len()-10] // données tronquées
	var zz bytes.Buffer
	w := zlib.NewWriter(&zz)
	w.Write(coupe)
	w.Close()
	if _, err := Lire(zz.Bytes()); !errors.Is(err, ErrFichier) {
		t.Fatalf("données tronquées : %v", err)
	}
}

func TestImporter(t *testing.T) {
	maintenant = func() time.Time { return time.Date(2026, 11, 7, 12, 0, 0, 0, time.Local) }
	defer func() { maintenant = time.Now }()
	c := cliniqueTest(t)
	db := c.DB
	// Un patient déjà enregistré ici (par l'import Excel) : son historique
	// MedicoSoft lui est rattaché.
	if _, err := patients.Creer(db, patients.Identite{Nom: "KABEYA", Prenom: "Marie", Sexe: "F", DateNaissance: "1985-01-02"}, "accueil", true); err != nil {
		t.Fatal(err)
	}
	s, err := Lire(medicosofttest.Fabriquer(medicosofttest.Exemple("2026-12-01 09:30:00")))
	if err != nil {
		t.Fatal(err)
	}
	compter := func(table string) int {
		var n int
		if err := db.QueryRow(`SELECT count(*) FROM ` + table).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	// L'essai n'enregistre rien.
	r, err := Importer(db, s, "directeur", true)
	if err != nil {
		t.Fatal(err)
	}
	if r.Clinique != "CLINIQUE DE TEST" || r.Du != "2023-02-27" || r.Au != "2023-04-01" || r.Factures != 2 {
		t.Fatalf("rapport : %+v", r)
	}
	if compter("consultations") != 0 || compter("patients") != 1 || compter("utilisateurs") != 0 {
		t.Fatal("l'essai a enregistré des données")
	}

	r, err = Importer(db, s, "directeur", false)
	if err != nil {
		t.Fatal(err)
	}
	attendu := map[string]Compte{
		"patients":      {Total: 3, Repris: 1, Deja: 2}, // KABEYA déjà ici, PC = doublon de PA
		"constantes":    {Total: 2, Repris: 1, Ecarte: 1},
		"consultations": {Total: 2, Repris: 2},
		"diagnostics":   {Total: 1, Repris: 1},
		"traitements":   {Total: 1, Repris: 1},
		"examens":       {Total: 3, Repris: 3}, // dont 1 non rendu
		"antecedents":   {Total: 1, Repris: 1},
		"rendezVous":    {Total: 3, Repris: 3}, // dont 2 passés
	}
	obtenu := map[string]Compte{"patients": r.Patients, "constantes": r.Constantes, "consultations": r.Consultations,
		"diagnostics": r.Diagnostics, "traitements": r.Traitements, "examens": r.Examens, "antecedents": r.Antecedents, "rendezVous": r.RendezVous}
	for k, v := range attendu {
		if obtenu[k] != v {
			t.Errorf("%s : %+v, attendu %+v", k, obtenu[k], v)
		}
	}
	if len(r.Comptes) != 2 || !strings.Contains(r.Comptes[0], "ms-mukendi") {
		t.Errorf("comptes : %v", r.Comptes)
	}

	// Le patient PA : identité, ancien numéro, adresse, profession.
	var id int64
	var numero, ancien, etat, ville, commune, profession string
	if err := db.QueryRow(`SELECT id, numero, ancien_numero, etat_civil, ville, commune, profession FROM patients WHERE nom = 'MBUYI'`).
		Scan(&id, &numero, &ancien, &etat, &ville, &commune, &profession); err != nil {
		t.Fatal(err)
	}
	if ancien != "CPAP23000001" || etat != "Marié(e)" || ville != "KINSHASA" || commune != "LEMBA" || profession != "ENSEIGNANT" {
		t.Errorf("patient : %s %s %s %s %s", ancien, etat, ville, commune, profession)
	}
	// Les deux consultations (dont celle de la fiche en double) vont au même dossier.
	var n int
	db.QueryRow(`SELECT count(*) FROM consultations WHERE patient_id = ?`, id).Scan(&n)
	if n != 2 {
		t.Errorf("consultations de MBUYI : %d", n)
	}
	var plainte, histoire, examen, conduite, ordonnance, statut, medecin string
	var actif int
	if err := db.QueryRow(`SELECT c.plainte, c.histoire, c.examen_physique, c.conduite, c.ordonnance_sortie, c.statut, u.nom_complet, u.actif
		FROM consultations c JOIN utilisateurs u ON u.id = c.medecin_id ORDER BY c.commence_le LIMIT 1`).
		Scan(&plainte, &histoire, &examen, &conduite, &ordonnance, &statut, &medecin, &actif); err != nil {
		t.Fatal(err)
	}
	if plainte != "Brûlures mictionnelles" || histoire != "Depuis 3 jours" || examen != "TR : prostate souple" || statut != "cloturee" {
		t.Errorf("consultation : %q %q %q %q", plainte, histoire, examen, statut)
	}
	if !strings.Contains(conduite, "Retour à domicile") || !strings.Contains(conduite, "Sortie : par ses propres moyens") || !strings.Contains(conduite, "23FM0000001") {
		t.Errorf("conduite : %q", conduite)
	}
	if ordonnance != "• Ciprofloxacine 500 mg — 1 cp matin et soir — 7 jours" {
		t.Errorf("ordonnance : %q", ordonnance)
	}
	if medecin != "Prof Mukendi" || actif != 0 {
		t.Errorf("médecin : %q actif %d", medecin, actif)
	}
	// La 2e consultation, saisie par l'infirmière, va au « Médecin de MedicoSoft ».
	db.QueryRow(`SELECT u.nom_complet FROM consultations c JOIN utilisateurs u ON u.id = c.medecin_id ORDER BY c.commence_le DESC LIMIT 1`).Scan(&medecin)
	if medecin != "Médecin de MedicoSoft" {
		t.Errorf("médecin de la 2e consultation : %q", medecin)
	}
	// Constantes : virgule, unités, taille en mètres.
	var temp, poids, taille float64
	var sys, dia, pouls int
	if err := db.QueryRow(`SELECT temperature, poids, taille, tension_systolique, tension_diastolique, pouls FROM constantes`).
		Scan(&temp, &poids, &taille, &sys, &dia, &pouls); err != nil {
		t.Fatal(err)
	}
	if temp != 37.2 || poids != 80 || taille != 175 || sys != 130 || dia != 85 || pouls != 72 {
		t.Errorf("constantes : %v %v %v %v %v %v", temp, poids, taille, sys, dia, pouls)
	}
	// Examens : résultat du labo avec unité et normes, compte rendu d'imagerie.
	var valeur, unite, normale string
	if err := db.QueryRow(`SELECT valeur, unite, normale FROM resultats`).Scan(&valeur, &unite, &normale); err != nil {
		t.Fatal(err)
	}
	if valeur != "11.6" || unite != "ng/ml" || normale != "0-4" {
		t.Errorf("résultat : %q %q %q", valeur, unite, normale)
	}
	var commentaire string
	db.QueryRow(`SELECT a.commentaire FROM analyses a JOIN demandes_examens d ON d.id = a.demande_id WHERE d.type = 'imagerie'`).Scan(&commentaire)
	if commentaire != "Prostate de 40 ml.\nConclusion : HBP" {
		t.Errorf("imagerie : %q", commentaire)
	}
	if n := compter("analyses WHERE etat = 'valide'"); n != 2 {
		t.Errorf("analyses validées : %d", n)
	}
	// L'examen jamais rendu reste dans sa consultation, hors de la file du
	// laboratoire (demande close).
	var statutDemande, note string
	if err := db.QueryRow(`SELECT d.statut, d.note FROM demandes_examens d LEFT JOIN analyses a ON a.demande_id = d.id
		WHERE a.id IS NULL`).Scan(&statutDemande, &note); err != nil {
		t.Fatal(err)
	}
	if statutDemande != "annule" || note != NoteNonRendu {
		t.Errorf("examen non rendu : %q %q", statutDemande, note)
	}
	// Rendez-vous passés : « arrivé » si consultation ce jour-là, sinon « prévu ».
	statuts := map[string]string{}
	rows, err := db.Query(`SELECT debut, statut FROM rendez_vous`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var d, s string
		rows.Scan(&d, &s)
		statuts[d] = s
	}
	rows.Close()
	if statuts["2023-03-15T14:00"] != "prevu" || statuts["2023-04-01T08:00"] != "arrive" || statuts["2026-12-01T09:30"] != "prevu" {
		t.Errorf("rendez-vous : %v", statuts)
	}

	// Antécédents et mode de vie dans le dossier médical.
	var chir, vie string
	db.QueryRow(`SELECT antecedents_chirurgicaux, mode_de_vie FROM dossiers_medicaux WHERE patient_id = ?`, id).Scan(&chir, &vie)
	if chir != "27/02/2023 : Appendicectomie" || vie != "Alcool : non" {
		t.Errorf("dossier : %q %q", chir, vie)
	}
	// Rendez-vous à venir seulement, sur le patient déjà enregistré ici.
	var debut, motif string
	db.QueryRow(`SELECT r.debut, r.motif FROM rendez_vous r JOIN patients p ON p.id = r.patient_id WHERE p.nom = 'KABEYA'`).Scan(&debut, &motif)
	if debut != "2026-12-01T09:30" || motif != "Résultats" {
		t.Errorf("rendez-vous : %q %q", debut, motif)
	}

	// Une 2e fois : rien de nouveau.
	avant := compter("consultations") + compter("constantes") + compter("analyses") + compter("utilisateurs") + compter("patients")
	r, err = Importer(db, s, "directeur", false)
	if err != nil {
		t.Fatal(err)
	}
	if r.Patients.Repris+r.Consultations.Repris+r.Examens.Repris+r.Constantes.Repris+r.RendezVous.Repris+r.Antecedents.Repris != 0 || len(r.Comptes) != 0 {
		t.Errorf("2e import : %+v", r)
	}
	if apres := compter("consultations") + compter("constantes") + compter("analyses") + compter("utilisateurs") + compter("patients"); apres != avant {
		t.Errorf("2e import : %d lignes au lieu de %d", apres, avant)
	}
	db.QueryRow(`SELECT antecedents_chirurgicaux FROM dossiers_medicaux WHERE patient_id = ?`, id).Scan(&chir)
	if chir != "27/02/2023 : Appendicectomie" {
		t.Errorf("antécédent répété : %q", chir)
	}
}

func TestTexte(t *testing.T) {
	for e, a := range map[string]string{
		"\r\nrdv\r\n\r\n\r\n.\r\n.\r\n": "rdv",
		"a\r\n\r\n\r\n\r\nb":            "a\n\nb",
		"  ":                            "",
	} {
		if g := texte(e); g != a {
			t.Errorf("texte(%q) = %q, attendu %q", e, g, a)
		}
	}
	if f, ok := nombre("107 kg"); !ok || f != 107 {
		t.Error("nombre")
	}
	if g := champsJSON(`{ "label2":"b", "label10":"c", "label1":"a" }`); g != "a\nb\nc" {
		t.Errorf("champsJSON : %q", g)
	}
}
