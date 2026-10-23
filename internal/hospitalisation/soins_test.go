package hospitalisation

import (
	"testing"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/parametres"
	"github.com/christiankass/kassmedical-plus/internal/patients"
)

func admettre(t *testing.T, k clinique_, patient, lit int64) *Sejour {
	t.Helper()
	s, err := Admettre(k.db, Admission{PatientID: patient, LitID: lit, MedecinID: k.medecin, Motif: "Paludisme grave"}, "dr.tshibanda")
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestHoraires(t *testing.T) {
	for entree, attendu := range map[string]string{
		"8h, 14h, 20h":    "08:00,14:00,20:00",
		"20:00 8h30 8h30": "08:30,20:00",
		"6;12;18;24h":     "",
		"midi":            "",
	} {
		h, err := lireHoraires(entree)
		got := ""
		if err == nil {
			got = h[0]
			for _, x := range h[1:] {
				got += "," + x
			}
		}
		if got != attendu {
			t.Errorf("%q : obtenu %q, attendu %q", entree, got, attendu)
		}
	}
}

func TestPlanDePrise(t *testing.T) {
	k := preparer(t)
	s := admettre(t, k, k.josephine, k.lit1)

	_, err := Prescrire(k.db, s.ID, NouvellePrescription{Medicament: "Artésunate", Dose: "120 mg", Horaires: "8h, 20h"}, "dr.tshibanda")
	if err != nil {
		t.Fatal(err)
	}
	p, err := Prescrire(k.db, s.ID, NouvellePrescription{Medicament: "Paracétamol 500 mg", Dose: "2 comprimés", Voie: "Orale",
		Horaires: "8h 14h 20h", Jours: 3}, "dr.tshibanda")
	if err != nil {
		t.Fatal(err)
	}
	if p.Debut != "2026-10-20" || p.Fin == nil || *p.Fin != "2026-10-22" || len(p.Prises) != 3 {
		t.Fatalf("prescription : %+v", p)
	}
	// Prescrit à 9 h : la prise de 6 h n'est pas due ce premier jour,
	// celle de 8 h l'est encore (moins d'une heure avant).
	if p6, err := Prescrire(k.db, s.ID, NouvellePrescription{Medicament: "Métronidazole", Dose: "500 mg", Horaires: "6h, 14h"}, "dr.tshibanda"); err != nil ||
		len(p6.Prises) != 1 || p6.Prises[0].Heure != "14:00" {
		t.Fatalf("premier jour : %v %+v", err, p6)
	}
	if !p.Prises[0].Passee || p.Prises[1].Passee {
		t.Fatalf("à 9 h, la prise de 8 h est passée, pas celle de 14 h : %+v", p.Prises)
	}

	// L'infirmier note la prise de 8 h, puis reporte celle de 14 h et la donne ensuite.
	if _, err := NoterPrise(k.db, p.ID, "2026-10-20", "08:00", "administre", "", "inf.mwamba"); err != nil {
		t.Fatal(err)
	}
	_, err = NoterPrise(k.db, p.ID, "2026-10-20", "08:00", "refuse", "Vomit", "inf.mwamba")
	saisie(t, err, "déjà notée")
	_, err = NoterPrise(k.db, p.ID, "2026-10-20", "14:00", "reporte", "", "inf.mwamba")
	saisie(t, err, "pourquoi")
	if _, err := NoterPrise(k.db, p.ID, "2026-10-20", "14:00", "reporte", "Au bloc", "inf.mwamba"); err != nil {
		t.Fatal(err)
	}
	if p, err = NoterPrise(k.db, p.ID, "2026-10-20", "14:00", "administre", "", "inf.mwamba"); err != nil {
		t.Fatal(err)
	}
	if p.Prises[0].Statut != "administre" || p.Prises[1].Statut != "administre" || p.Prises[2].Statut != "" {
		t.Fatalf("prises : %+v", p.Prises)
	}
	_, err = NoterPrise(k.db, p.ID, "2026-10-20", "09:00", "administre", "", "inf.mwamba")
	saisie(t, err, "pas prévue")
	_, err = NoterPrise(k.db, p.ID, "2026-10-23", "08:00", "administre", "", "inf.mwamba")
	saisie(t, err, "pas prévue")
	_, err = NoterPrise(k.db, p.ID, "2026-10-21", "08:00", "administre", "", "inf.mwamba")
	saisie(t, err, "jour à venir")

	// Le médecin arrête le paracétamol à 9 h : la prise de 20 h disparaît.
	if p, err = Arreter(k.db, p.ID, "dr.tshibanda"); err != nil {
		t.Fatal(err)
	}
	if len(p.Prises) != 2 {
		t.Fatalf("après l'arrêt, les deux prises notées restent seules : %+v", p.Prises)
	}
	l, err := Traitement(k.db, s.ID, "2026-10-21")
	if err != nil {
		t.Fatal(err)
	}
	if len(l) != 3 || l[1].Medicament != "Artésunate" || len(l[1].Prises) != 2 || len(l[0].Prises) != 2 || len(l[2].Prises) != 0 {
		t.Fatalf("traitement du lendemain : %+v", l)
	}

	// Après la sortie, plus rien ne se note.
	if _, err := Sortie(k.db, s.ID, "gueri", "", "dr.tshibanda"); err != nil {
		t.Fatal(err)
	}
	_, err = NoterPrise(k.db, l[1].ID, "2026-10-20", "20:00", "administre", "", "inf.mwamba")
	saisie(t, err, "terminé")
}

func TestObservations(t *testing.T) {
	k := preparer(t)
	s := admettre(t, k, k.josephine, k.lit1)
	_, err := Observer(k.db, s.ID, NouvelleObservation{Observation: "  "}, "inf.mwamba", "infirmier")
	saisie(t, err, "Écrivez une observation")
	temp, haute := 39.2, 130.0
	_, err = Observer(k.db, s.ID, NouvelleObservation{Constantes: &patients.Constantes{Temperature: &temp, TensionSystolique: &haute}},
		"inf.mwamba", "infirmier")
	saisie(t, err, "deux chiffres")
	o, err := Observer(k.db, s.ID, NouvelleObservation{Observation: "Fébrile, frissons.\n\n\n\nConscient.", Soins: "Pose de voie veineuse",
		Constantes: &patients.Constantes{Temperature: &temp}}, "inf.mwamba", "infirmier")
	if err != nil {
		t.Fatal(err)
	}
	if o.Observation != "Fébrile, frissons.\n\nConscient." || o.Constantes == nil || o.Constantes.Anomalies["temperature"] != "haut" {
		t.Fatalf("observation : %+v", o)
	}
	if _, err := Observer(k.db, s.ID, NouvelleObservation{Soins: "Toilette"}, "inf.mwamba", "infirmier"); err != nil {
		t.Fatal(err)
	}
	l, err := Observations(k.db, s.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(l) != 2 || l[1].Constantes == nil || l[0].Constantes != nil {
		t.Fatalf("observations : %+v", l)
	}
	c, err := ConstantesDuSejour(k.db, s)
	if err != nil || len(c) != 1 {
		t.Fatalf("constantes du séjour : %v %+v", err, c)
	}
}

func TestCompteRendu(t *testing.T) {
	k := preparer(t)
	s := admettre(t, k, k.josephine, k.mat1)
	cr := CompteRendu{DateOperation: "2026-10-20", HeureDebut: "07:10", HeureFin: "08:05", ChirurgienID: k.medecin,
		Aides: "Dr Ilunga", Indication: "Souffrance fœtale aiguë", Acte: "Césarienne segmentaire", Anesthesie: "Rachianesthésie",
		Deroulement: "Incision de Pfannenstiel.\nExtraction d'un nouveau-né vivant."}
	_, err := EnregistrerCompteRendu(k.db, s.ID, 0, CompteRendu{DateOperation: "2026-10-21", ChirurgienID: k.medecin}, "dr.tshibanda")
	saisie(t, err, "futur")
	mauvais := cr
	mauvais.ChirurgienID = k.infirmier
	_, err = EnregistrerCompteRendu(k.db, s.ID, 0, mauvais, "dr.tshibanda")
	saisie(t, err, "chirurgien")
	c, err := EnregistrerCompteRendu(k.db, s.ID, 0, cr, "dr.tshibanda")
	if err != nil {
		t.Fatal(err)
	}
	if c.Chirurgien != "Dr Tshibanda" || c.ModifieLe != nil {
		t.Fatalf("compte rendu : %+v", c)
	}
	cr.Suites = "Lever précoce. Ablation de la sonde à J1."
	if c, err = EnregistrerCompteRendu(k.db, 0, c.ID, cr, "dr.tshibanda"); err != nil || c.ModifieLe == nil || c.Suites == "" {
		t.Fatalf("correction : %v %+v", err, c)
	}

	// Les modèles se remplacent par leur nom.
	m := Modele{Nom: "Césarienne", Acte: cr.Acte, Anesthesie: cr.Anesthesie, Deroulement: cr.Deroulement}
	if _, err := EnregistrerModele(k.db, m, "dr.tshibanda"); err != nil {
		t.Fatal(err)
	}
	m.Nom, m.Suites = "CÉSARIENNE", "Lever précoce"
	if _, err := EnregistrerModele(k.db, m, "dr.tshibanda"); err != nil {
		t.Fatal(err)
	}
	m.Nom = "césarienne"
	if got, err := EnregistrerModele(k.db, m, "dr.tshibanda"); err != nil || got.Nom != "Césarienne" {
		t.Fatalf("modèle remplacé : %v %+v", err, got)
	}
	l, _ := Modeles(k.db)
	if len(l) != 2 {
		t.Fatalf("NOCASE ne replie que l'ASCII : deux modèles attendus, %+v", l)
	}

	if _, err := Sortie(k.db, s.ID, "gueri", "", "dr.tshibanda"); err != nil {
		t.Fatal(err)
	}
	_, err = EnregistrerCompteRendu(k.db, 0, c.ID, cr, "dr.tshibanda")
	saisie(t, err, "terminé")
}

func TestFrais(t *testing.T) {
	k := preparer(t)
	s := admettre(t, k, k.josephine, k.lit1) // lundi 20 à 9 h, 20 000 par jour
	// Le directeur augmente le prix du lit 2 avant le transfert ; celui
	// du lit 1 change après l'entrée : il ne compte pas.
	if _, err := parametres.EnregistrerLit(k.db, parametres.Lit{ID: k.lit2, Nom: "MI-2", Chambre: "Chambre 1", ServiceID: &k.medecine, PrixJour: 25000, Actif: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := parametres.EnregistrerLit(k.db, parametres.Lit{ID: k.lit1, Nom: "MI-1", Chambre: "Chambre 1", ServiceID: &k.medecine, PrixJour: 99000, Actif: true}); err != nil {
		t.Fatal(err)
	}
	maintenant = func() time.Time { return neufHeures.Add(26 * time.Hour) } // mardi 11 h
	if _, err := Transferer(k.db, s.ID, k.lit2, "", "dr.tshibanda"); err != nil {
		t.Fatal(err)
	}
	maintenant = func() time.Time { return neufHeures.Add(50 * time.Hour) } // mercredi 11 h
	if _, err := Transferer(k.db, s.ID, k.mat1, "", "dr.tshibanda"); err != nil {
		t.Fatal(err)
	}
	maintenant = func() time.Time { return neufHeures.Add(52 * time.Hour) } // mercredi 13 h
	if _, err := Sortie(k.db, s.ID, "gueri", "", "dr.tshibanda"); err != nil {
		t.Fatal(err)
	}
	f, err := FraisSejour(k.db, s.ID)
	if err != nil {
		t.Fatal(err)
	}
	// MI-1 : lundi ; MI-2 : mardi ; MAT-1 (gratuit) : mercredi.
	if len(f) != 3 || f[0].Jours != 1 || f[0].PrixJour != 20000 || f[1].Jours != 1 || f[1].PrixJour != 25000 || f[2].Jours != 1 || f[2].PrixJour != 0 {
		t.Fatalf("frais : %+v", f)
	}
}
