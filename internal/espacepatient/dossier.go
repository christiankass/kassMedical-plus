package espacepatient

import (
	"database/sql"
	"errors"

	"github.com/christiankass/kassmedical-plus/internal/accueil"
	"github.com/christiankass/kassmedical-plus/internal/caisse"
	"github.com/christiankass/kassmedical-plus/internal/consultations"
	"github.com/christiankass/kassmedical-plus/internal/laboratoire"
	"github.com/christiankass/kassmedical-plus/internal/patients"
	"github.com/christiankass/kassmedical-plus/internal/pharmacie"
)

// Ce que le patient voit de son dossier. Rien n'y est modifiable, et
// chaque lecture est limitée à son propre dossier.

// Moi est le patient connecté.
type Moi struct {
	ID         int64  `json:"id"`
	Numero     string `json:"numero"`
	NomComplet string `json:"nomComplet"`
	Prenom     string `json:"prenom"`
	Sexe       string `json:"sexe"`
	Age        int    `json:"age"`
}

// LireMoi renvoie l'identité du patient.
func LireMoi(db *sql.DB, patientID int64) (*Moi, error) {
	p, err := patients.Lire(db, patientID)
	if errors.Is(err, patients.ErrIntrouvable) {
		return nil, ErrIntrouvable
	}
	if err != nil {
		return nil, err
	}
	return &Moi{ID: p.ID, Numero: p.Numero, NomComplet: p.NomComplet(), Prenom: p.Prenom, Sexe: p.Sexe,
		Age: p.Age(maintenant())}, nil
}

// RendezVous est un rendez-vous vu par le patient.
type RendezVous struct {
	ID      int64  `json:"id"`
	Debut   string `json:"debut"` // heure locale, AAAA-MM-JJTHH:MM
	Duree   int    `json:"duree"`
	Medecin string `json:"medecin"`
	Service string `json:"service"`
	Salle   string `json:"salle"`
	Motif   string `json:"motif"`
	Statut  string `json:"statut"` // prevu, arrive, absent, annule
	// Teleconsultation : rendez-vous à distance, rejoint depuis cet
	// espace par un appel vidéo.
	Teleconsultation bool `json:"teleconsultation"`
	// APayer : téléconsultation pas encore payée (l'appel ne s'ouvre pas).
	APayer *caisse.PaiementTeleconsultation `json:"aPayer"`
}

func rendezVous(l []accueil.RendezVous) []RendezVous {
	res := make([]RendezVous, 0, len(l))
	for _, r := range l {
		res = append(res, RendezVous{ID: r.ID, Debut: r.Debut, Duree: r.Duree, Medecin: r.Medecin, Service: r.Service,
			Salle: r.Salle, Motif: r.Motif, Statut: r.Statut, Teleconsultation: r.Teleconsultation})
	}
	return res
}

// Medicament est une ligne d'ordonnance vue par le patient.
type Medicament struct {
	Libelle   string `json:"libelle"`
	Posologie string `json:"posologie"`
	Voie      string `json:"voie"`
	Duree     string `json:"duree"`
	Quantite  int64  `json:"quantite"`
}

// Ordonnance est une ordonnance vue par le patient.
type Ordonnance struct {
	Le          string       `json:"le"`
	Medecin     string       `json:"medecin"`
	Statut      string       `json:"statut"`
	Remarques   string       `json:"remarques"`
	Medicaments []Medicament `json:"medicaments"`
}

// Teleconsultation est le compte rendu d'une téléconsultation clôturée,
// tel que le patient le voit : ce que le médecin a trouvé, ses conseils
// et les examens à faire. Les notes de l'examen restent au dossier.
type Teleconsultation struct {
	Le          string   `json:"le"`
	Medecin     string   `json:"medecin"`
	Diagnostics []string `json:"diagnostics"`
	Conseils    string   `json:"conseils"`
	Examens     []string `json:"examens"`
}

// Dossier est tout ce que le patient voit, sauf le détail des factures.
type Dossier struct {
	Teleconsultations []Teleconsultation            `json:"teleconsultations"`
	Prochains         []RendezVous                  `json:"prochains"`
	Passes            []RendezVous                  `json:"passes"`
	Resultats         []laboratoire.ResultatPatient `json:"resultats"`
	Ordonnances       []Ordonnance                  `json:"ordonnances"`
	Factures          []caisse.Resume               `json:"factures"`
	ResteAPayer       int64                         `json:"resteAPayer"`
}

// NombrePasses est le nombre de rendez-vous passés montrés.
const NombrePasses = 10

// LireDossier rassemble ce que le patient voit de son dossier.
func LireDossier(db *sql.DB, patientID int64) (*Dossier, error) {
	var d Dossier
	prochains, err := accueil.ProchainsRendezVous(db, patientID)
	if err != nil {
		return nil, err
	}
	passes, err := accueil.RendezVousPasses(db, patientID, NombrePasses)
	if err != nil {
		return nil, err
	}
	d.Prochains, d.Passes = rendezVous(prochains), rendezVous(passes)
	for i, r := range prochains {
		if !r.Teleconsultation {
			continue
		}
		p, err := caisse.EtatTeleconsultation(db, r.ID, r.Prix)
		if err != nil {
			return nil, err
		}
		if p != nil && !p.Paye {
			d.Prochains[i].APayer = p
		}
	}
	if d.Teleconsultations, err = teleconsultations(db, patientID); err != nil {
		return nil, err
	}

	if d.Resultats, err = laboratoire.ResultatsPatient(db, patientID); err != nil {
		return nil, err
	}

	ordonnances, err := pharmacie.OrdonnancesPatient(db, patientID)
	if err != nil {
		return nil, err
	}
	d.Ordonnances = []Ordonnance{}
	for _, o := range ordonnances {
		x := Ordonnance{Le: o.CreeLe, Medecin: o.Medecin, Statut: o.Statut, Remarques: o.Remarques, Medicaments: []Medicament{}}
		if o.EmiseLe != nil {
			x.Le = *o.EmiseLe
		}
		for _, l := range o.Lignes {
			x.Medicaments = append(x.Medicaments, Medicament{Libelle: l.Libelle, Posologie: l.Posologie, Voie: l.Voie,
				Duree: l.Duree, Quantite: l.Quantite})
		}
		d.Ordonnances = append(d.Ordonnances, x)
	}

	factures, err := caisse.Factures(db, caisse.Filtre{PatientID: &patientID})
	if err != nil {
		return nil, err
	}
	d.Factures = []caisse.Resume{}
	for _, f := range factures {
		if f.Statut == "annulee" {
			continue // annulée : le patient ne la doit pas
		}
		d.ResteAPayer += f.Reste
		d.Factures = append(d.Factures, f)
	}
	return &d, nil
}

// LireFacture renvoie une facture du patient, avec ses lignes et ses
// reçus. Une facture d'un autre patient est introuvable.
func LireFacture(db *sql.DB, patientID, factureID int64) (*caisse.Facture, error) {
	f, err := caisse.Lire(db, factureID)
	if errors.Is(err, caisse.ErrIntrouvable) {
		return nil, ErrIntrouvable
	}
	if err != nil {
		return nil, err
	}
	if f.Patient == nil || f.Patient.ID != patientID || f.Statut == "annulee" {
		return nil, ErrIntrouvable
	}
	return f, nil
}

// NombreTeleconsultations est le nombre de comptes rendus montrés.
const NombreTeleconsultations = 10

// teleconsultations renvoie les comptes rendus des dernières
// téléconsultations clôturées du patient.
func teleconsultations(db *sql.DB, patientID int64) ([]Teleconsultation, error) {
	rows, err := db.Query(`SELECT c.id FROM consultations c JOIN passages p ON p.id = c.passage_id
		JOIN rendez_vous r ON r.id = p.rendez_vous_id
		WHERE c.patient_id = ? AND c.statut = 'cloturee' AND r.teleconsultation = 1
		ORDER BY c.cloture_le DESC LIMIT ?`, patientID, NombreTeleconsultations)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	res := []Teleconsultation{}
	for _, id := range ids {
		c, err := consultations.Lire(db, id)
		if err != nil {
			return nil, err
		}
		t := Teleconsultation{Le: c.CommenceLe, Medecin: c.Medecin, Conseils: c.Conduite, Diagnostics: []string{}, Examens: []string{}}
		if c.ClotureLe != nil {
			t.Le = *c.ClotureLe
		}
		for _, x := range c.Diagnostics {
			t.Diagnostics = append(t.Diagnostics, x.Libelle)
		}
		for _, e := range c.Examens {
			if e.Statut != "annule" {
				t.Examens = append(t.Examens, e.Libelle)
			}
		}
		res = append(res, t)
	}
	return res, nil
}
