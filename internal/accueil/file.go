package accueil

import (
	"database/sql"
	"errors"
	"time"
)

// Passage est la venue d'un patient un jour donné : une ligne de la file
// d'attente, de l'arrivée à la sortie.
type Passage struct {
	ID           int64   `json:"id"`
	Jour         string  `json:"jour"`
	Numero       int     `json:"numero"` // numéro d'ordre du jour
	Patient      Patient `json:"patient"`
	RendezVousID *int64  `json:"rendezVousId"`
	Orientation
	Noms
	Prix     int64   `json:"prix"`
	Motif    string  `json:"motif"`
	Statut   string  `json:"statut"` // attente, consultation, sorti, parti
	ArriveLe string  `json:"arriveLe"`
	AppeleLe *string `json:"appeleLe"`
	SortiLe  *string `json:"sortiLe"`
	CreePar  string  `json:"creePar"`
}

// Arrivee est ce que l'accueil saisit quand un patient arrive.
type Arrivee struct {
	PatientID    int64  `json:"patientId"`
	RendezVousID *int64 `json:"rendezVousId"`
	Orientation
	Motif string `json:"motif"`
}

// Statuts d'un passage, dans l'ordre de la journée du patient.
var Statuts = []string{"attente", "consultation", "sorti", "parti"}

// suivants dit vers quels statuts on peut passer depuis chaque statut.
// « parti » : le patient est reparti sans être vu.
var suivants = map[string][]string{
	"attente":      {"consultation", "parti"},
	"consultation": {"sorti", "attente"},
}

// EnregistrerArrivee met le patient dans la file du jour. Venant d'un
// rendez-vous, il en reprend l'orientation si rien d'autre n'est choisi.
func EnregistrerArrivee(db *sql.DB, a Arrivee, auteur string) (*Passage, error) {
	if err := patientActif(db, a.PatientID); err != nil {
		return nil, err
	}
	jour := maintenant().Format(formatJour)
	teleconsultation := false
	if a.RendezVousID != nil {
		r, err := LireRendezVous(db, *a.RendezVousID)
		if errors.Is(err, ErrIntrouvable) || (err == nil && r.Patient.ID != a.PatientID) {
			return nil, ErreurSaisie("Ce rendez-vous n'est pas celui de ce patient.")
		}
		if err != nil {
			return nil, err
		}
		if r.Statut != "prevu" || r.Debut[:10] != jour {
			return nil, ErreurSaisie("Seul un rendez-vous prévu aujourd'hui peut être marqué « arrivé ».")
		}
		if a.MedecinID == nil && a.ServiceID == nil {
			a.Orientation = r.Orientation
		}
		if a.Motif == "" {
			a.Motif = r.Motif
		}
		teleconsultation = r.Teleconsultation
	}
	prix, err := a.Orientation.verifier(db)
	if err != nil {
		return nil, err
	}
	if teleconsultation {
		// Une téléconsultation se facture avec son rendez-vous, au prix
		// figé à sa prise : rien de plus à payer ici.
		prix = 0
	}
	if a.Motif, err = motif(a.Motif); err != nil {
		return nil, err
	}

	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var enCours int
	if err := tx.QueryRow(`SELECT count(*) FROM passages WHERE patient_id = ? AND jour = ?
		AND statut IN ('attente', 'consultation')`, a.PatientID, jour).Scan(&enCours); err != nil {
		return nil, err
	}
	if enCours > 0 {
		return nil, ErreurSaisie("Ce patient est déjà dans la file d'attente.")
	}
	var numero int
	if err := tx.QueryRow(`SELECT coalesce(max(numero), 0) + 1 FROM passages WHERE jour = ?`, jour).Scan(&numero); err != nil {
		return nil, err
	}
	res, err := tx.Exec(`INSERT INTO passages (jour, numero, patient_id, rendez_vous_id, medecin_id, service_id,
		salle_id, type_consultation_id, prix, motif, arrive_le, cree_par) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		jour, numero, a.PatientID, a.RendezVousID, a.MedecinID, a.ServiceID, a.SalleID, a.TypeConsultationID,
		prix, a.Motif, horodatage(), auteur)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	if a.RendezVousID != nil {
		if _, err := tx.Exec(`UPDATE rendez_vous SET statut = 'arrive', modifie_le = ?, modifie_par = ? WHERE id = ?`,
			horodatage(), auteur, *a.RendezVousID); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return LirePassage(db, id)
}

// CommencerTeleconsultation prépare l'appel d'une téléconsultation
// prévue aujourd'hui : le patient entre dans la file du jour comme s'il
// était arrivé (une seule fois), et le médecin peut ouvrir la
// consultation. Seul le médecin du rendez-vous peut la commencer.
func CommencerTeleconsultation(db *sql.DB, rdvID, medecinID int64, auteur string) (*Passage, error) {
	r, err := LireRendezVous(db, rdvID)
	if err != nil {
		return nil, err
	}
	switch {
	case !r.Teleconsultation:
		return nil, ErreurSaisie("Ce rendez-vous n'est pas une téléconsultation.")
	case r.MedecinID == nil || *r.MedecinID != medecinID:
		return nil, ErreurSaisie("Cette téléconsultation est prévue avec un autre médecin.")
	case r.Debut[:10] != maintenant().Format(formatJour):
		return nil, ErreurSaisie("Une téléconsultation se commence le jour du rendez-vous.")
	case r.Statut == "annule" || r.Statut == "absent":
		return nil, ErreurSaisie("Ce rendez-vous est annulé ou noté absent. Rétablissez-le d'abord.")
	case r.Statut == "arrive":
		var id int64
		err := db.QueryRow(`SELECT id FROM passages WHERE rendez_vous_id = ? ORDER BY id DESC LIMIT 1`, rdvID).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrIntrouvable
		}
		if err != nil {
			return nil, err
		}
		return LirePassage(db, id)
	}
	return EnregistrerArrivee(db, Arrivee{PatientID: r.Patient.ID, RendezVousID: &rdvID}, auteur)
}

// TeleconsultationsDuJour renvoie les téléconsultations du jour d'un
// médecin, prévues ou en cours (pas encore finies).
func TeleconsultationsDuJour(db *sql.DB, medecinID int64) ([]RendezVous, error) {
	j := maintenant().Format(formatJour)
	fin := maintenant().AddDate(0, 0, 1).Format(formatJour)
	return listerRendezVous(db, `SELECT x.id, x.debut, x.duree, x.motif, x.statut, x.cree_par, x.modifie_par, x.teleconsultation, x.prix, `+
		colonnesCommunes+` FROM rendez_vous x `+jointures+`
		WHERE x.teleconsultation = 1 AND x.medecin_id = ? AND (x.statut = 'prevu' OR (x.statut = 'arrive' AND EXISTS
			(SELECT 1 FROM passages pa WHERE pa.rendez_vous_id = x.id AND pa.statut IN ('attente', 'consultation'))))
		AND x.debut >= ? AND x.debut < ?
		ORDER BY x.debut`, medecinID, j, fin)
}

// RendezVousDuPassage renvoie le rendez-vous d'où vient un passage, s'il
// y en a un.
func RendezVousDuPassage(db *sql.DB, passageID int64) (*RendezVous, error) {
	var id sql.NullInt64
	err := db.QueryRow(`SELECT rendez_vous_id FROM passages WHERE id = ?`, passageID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !id.Valid) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return LireRendezVous(db, id.Int64)
}

// ChangerStatut fait avancer le patient dans la file : appelé en
// consultation, sorti, ou reparti sans être vu. Un patient appelé par
// erreur peut être remis en attente.
func ChangerStatut(db *sql.DB, id int64, statut string) error {
	p, err := LirePassage(db, id)
	if err != nil {
		return err
	}
	if !dansListe(statut, suivants[p.Statut]) {
		if p.Statut == "sorti" || p.Statut == "parti" {
			return ErreurSaisie("Ce passage est terminé : il ne peut plus changer.")
		}
		return ErreurSaisie("Ce changement n'est pas possible.")
	}
	now := horodatage()
	switch statut {
	case "consultation":
		_, err = db.Exec(`UPDATE passages SET statut = ?, appele_le = ? WHERE id = ?`, statut, now, id)
	case "attente":
		_, err = db.Exec(`UPDATE passages SET statut = ?, appele_le = NULL WHERE id = ?`, statut, id)
	default:
		_, err = db.Exec(`UPDATE passages SET statut = ?, sorti_le = ? WHERE id = ?`, statut, now, id)
	}
	return err
}

// Reorienter change le médecin, le service, la salle ou le type de
// consultation d'un patient qui attend encore.
func Reorienter(db *sql.DB, id int64, o Orientation) error {
	p, err := LirePassage(db, id)
	if err != nil {
		return err
	}
	if p.Statut != "attente" {
		return ErreurSaisie("On ne peut réorienter qu'un patient qui attend encore.")
	}
	prix, err := o.verifier(db)
	if err != nil {
		return err
	}
	_, err = db.Exec(`UPDATE passages SET medecin_id = ?, service_id = ?, salle_id = ?, type_consultation_id = ?,
		prix = ? WHERE id = ?`, o.MedecinID, o.ServiceID, o.SalleID, o.TypeConsultationID, prix, id)
	return err
}

// File renvoie les passages d'un jour (AAAA-MM-JJ), par ordre d'arrivée.
func File(db *sql.DB, jour string) ([]Passage, error) {
	if _, err := time.Parse(formatJour, jour); err != nil {
		return nil, ErreurSaisie("La date n'est pas valide.")
	}
	return listerPassages(db, `WHERE x.jour = ? ORDER BY x.numero`, jour)
}

// Aujourdhui renvoie la date du jour, AAAA-MM-JJ.
func Aujourdhui() string { return maintenant().Format(formatJour) }

// LirePassage renvoie un passage.
func LirePassage(db *sql.DB, id int64) (*Passage, error) {
	l, err := listerPassages(db, `WHERE x.id = ?`, id)
	if err != nil {
		return nil, err
	}
	if len(l) == 0 {
		return nil, ErrIntrouvable
	}
	return &l[0], nil
}

func listerPassages(db *sql.DB, fin string, args ...any) ([]Passage, error) {
	rows, err := db.Query(`SELECT x.id, x.jour, x.numero, x.rendez_vous_id, x.prix, x.motif, x.statut, x.arrive_le,
		x.appele_le, x.sorti_le, x.cree_par, `+colonnesCommunes+` FROM passages x `+jointures+` `+fin, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	res := []Passage{}
	for rows.Next() {
		var p Passage
		var c communs
		cibles := append([]any{&p.ID, &p.Jour, &p.Numero, &p.RendezVousID, &p.Prix, &p.Motif, &p.Statut, &p.ArriveLe,
			&p.AppeleLe, &p.SortiLe, &p.CreePar}, c.cibles(&p.Patient, &p.Orientation, &p.Noms)...)
		if err := rows.Scan(cibles...); err != nil {
			return nil, err
		}
		c.completer(&p.Patient)
		res = append(res, p)
	}
	return res, rows.Err()
}

func dansListe(v string, l []string) bool {
	for _, x := range l {
		if x == v {
			return true
		}
	}
	return false
}
