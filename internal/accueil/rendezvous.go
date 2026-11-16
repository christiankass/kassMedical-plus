package accueil

import (
	"database/sql"
	"fmt"
	"time"
)

// RendezVous est un rendez-vous dans l'agenda.
type RendezVous struct {
	ID      int64   `json:"id"`
	Patient Patient `json:"patient"`
	Debut   string  `json:"debut"` // heure locale, AAAA-MM-JJTHH:MM
	Duree   int     `json:"duree"` // minutes
	Orientation
	Noms
	Motif  string `json:"motif"`
	Statut string `json:"statut"` // prevu, arrive, absent, annule
	// Teleconsultation : le rendez-vous se fait à distance, par appel
	// vidéo depuis l'espace patient.
	Teleconsultation bool   `json:"teleconsultation"`
	Prix             int64  `json:"prix"` // prix figé d'une téléconsultation, 0 sinon
	CreePar          string `json:"creePar"`
	ModifiePar       string `json:"modifiePar"`
}

// NouveauRendezVous est ce qu'on saisit pour prendre un rendez-vous.
type NouveauRendezVous struct {
	PatientID int64  `json:"patientId"`
	Debut     string `json:"debut"`
	Duree     int    `json:"duree"`
	Orientation
	Motif            string `json:"motif"`
	Teleconsultation bool   `json:"teleconsultation"`
}

// Durées proposées, en minutes.
const (
	DureeMin    = 5
	DureeMax    = 240
	DureeParDef = 20
)

// statuts d'un rendez-vous qui occupent un créneau.
const occupe = `('prevu', 'arrive')`

// PrendreRendezVous inscrit un rendez-vous dans l'agenda. Il refuse un
// créneau déjà pris par le même médecin, la même salle ou le même patient.
func PrendreRendezVous(db *sql.DB, r NouveauRendezVous, auteur string) (int64, error) {
	if err := patientActif(db, r.PatientID); err != nil {
		return 0, err
	}
	debut, err := time.ParseInLocation(formatHeure, r.Debut, time.Local)
	if err != nil {
		return 0, ErreurSaisie("Choisissez la date et l'heure du rendez-vous.")
	}
	if debut.Before(maintenant().Add(-time.Hour)) {
		return 0, ErreurSaisie("Cette date est déjà passée.")
	}
	if debut.After(maintenant().AddDate(1, 0, 0)) {
		return 0, ErreurSaisie("Un rendez-vous se prend au plus un an à l'avance.")
	}
	if r.Duree == 0 {
		r.Duree = DureeParDef
	}
	if r.Duree < DureeMin || r.Duree > DureeMax {
		return 0, ErreurSaisie(fmt.Sprintf("La durée doit être entre %d et %d minutes.", DureeMin, DureeMax))
	}
	if r.Teleconsultation {
		// À distance : le patient ne vient pas, il n'occupe aucune salle.
		// Il faut savoir quel médecin l'appellera.
		if r.MedecinID == nil {
			return 0, ErreurSaisie("Choisissez le médecin qui fera la téléconsultation.")
		}
		r.SalleID = nil
	}
	prix, err := r.Orientation.verifier(db)
	if err != nil {
		return 0, err
	}
	if !r.Teleconsultation {
		prix = 0 // payé à l'arrivée, au prix du jour
	}
	if r.Motif, err = motif(r.Motif); err != nil {
		return 0, err
	}
	fin := debut.Add(time.Duration(r.Duree) * time.Minute)
	if err := conflit(db, r, debut, fin); err != nil {
		return 0, err
	}
	now := horodatage()
	res, err := db.Exec(`INSERT INTO rendez_vous (patient_id, debut, duree, medecin_id, service_id, salle_id,
		type_consultation_id, motif, teleconsultation, prix, cree_le, cree_par, modifie_le, modifie_par)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.PatientID, debut.Format(formatHeure), r.Duree, r.MedecinID, r.ServiceID, r.SalleID, r.TypeConsultationID,
		r.Motif, r.Teleconsultation, prix, now, auteur, now, auteur)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// conflit cherche un rendez-vous du même jour qui chevauche le créneau.
func conflit(db *sql.DB, r NouveauRendezVous, debut, fin time.Time) error {
	rows, err := db.Query(`SELECT debut, duree, patient_id, medecin_id, salle_id FROM rendez_vous
		WHERE statut IN `+occupe+` AND debut >= ? AND debut < ?`,
		debut.Format(formatJour), debut.AddDate(0, 0, 1).Format(formatJour))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var d string
		var duree int
		var patient int64
		var medecin, salle *int64
		if err := rows.Scan(&d, &duree, &patient, &medecin, &salle); err != nil {
			return err
		}
		autreDebut, err := time.ParseInLocation(formatHeure, d, time.Local)
		if err != nil {
			continue
		}
		autreFin := autreDebut.Add(time.Duration(duree) * time.Minute)
		if !debut.Before(autreFin) || !autreDebut.Before(fin) {
			continue // pas de chevauchement
		}
		heure := autreDebut.Format("15:04")
		switch {
		case patient == r.PatientID:
			return ErreurSaisie("Ce patient a déjà un rendez-vous à " + heure + ".")
		case egal(medecin, r.MedecinID):
			return ErreurSaisie("Ce médecin a déjà un rendez-vous à " + heure + ". Choisissez une autre heure.")
		case egal(salle, r.SalleID):
			return ErreurSaisie("Cette salle est déjà prise à " + heure + ". Choisissez une autre heure ou une autre salle.")
		}
	}
	return rows.Err()
}

func egal(a, b *int64) bool { return a != nil && b != nil && *a == *b }

// Agenda renvoie les rendez-vous d'un jour (AAAA-MM-JJ), par heure, y
// compris les annulés. Un filtre vide montre tout.
func Agenda(db *sql.DB, jour string, filtre Orientation) ([]RendezVous, error) {
	j, err := time.ParseInLocation(formatJour, jour, time.Local)
	if err != nil {
		return nil, ErreurSaisie("La date n'est pas valide.")
	}
	q := `SELECT x.id, x.debut, x.duree, x.motif, x.statut, x.cree_par, x.modifie_par, x.teleconsultation, x.prix, ` + colonnesCommunes +
		` FROM rendez_vous x ` + jointures + ` WHERE x.debut >= ? AND x.debut < ?`
	args := []any{j.Format(formatJour), j.AddDate(0, 0, 1).Format(formatJour)}
	for _, f := range []struct {
		col string
		id  *int64
	}{{"medecin_id", filtre.MedecinID}, {"service_id", filtre.ServiceID}, {"salle_id", filtre.SalleID}} {
		if f.id != nil {
			q += ` AND x.` + f.col + ` = ?`
			args = append(args, *f.id)
		}
	}
	return listerRendezVous(db, q+` ORDER BY x.debut, x.id`, args...)
}

// ProchainsRendezVous renvoie les rendez-vous à venir d'un patient, et
// les téléconsultations commencées mais pas encore finies (l'appel peut
// être en cours).
func ProchainsRendezVous(db *sql.DB, patientID int64) ([]RendezVous, error) {
	return listerRendezVous(db, `SELECT x.id, x.debut, x.duree, x.motif, x.statut, x.cree_par, x.modifie_par, x.teleconsultation, x.prix, `+
		colonnesCommunes+` FROM rendez_vous x `+jointures+`
		WHERE x.patient_id = ? AND (x.statut = 'prevu' OR (x.statut = 'arrive' AND x.teleconsultation = 1 AND EXISTS (SELECT 1 FROM passages pa WHERE pa.rendez_vous_id = x.id AND pa.statut IN ('attente', 'consultation'))))
		AND x.debut >= ? ORDER BY x.debut`,
		patientID, maintenant().Format(formatJour))
}

// RendezVousPasses renvoie les derniers rendez-vous passés d'un patient
// (ou annulés), le plus récent d'abord.
func RendezVousPasses(db *sql.DB, patientID int64, n int) ([]RendezVous, error) {
	return listerRendezVous(db, `SELECT x.id, x.debut, x.duree, x.motif, x.statut, x.cree_par, x.modifie_par, x.teleconsultation, x.prix, `+
		colonnesCommunes+` FROM rendez_vous x `+jointures+`
		WHERE x.patient_id = ? AND ((x.statut <> 'prevu' AND NOT ((x.statut = 'arrive' AND x.teleconsultation = 1 AND EXISTS (SELECT 1 FROM passages pa WHERE pa.rendez_vous_id = x.id AND pa.statut IN ('attente', 'consultation'))) AND x.debut >= ?2))
		OR x.debut < ?2) ORDER BY x.debut DESC LIMIT ?3`,
		patientID, maintenant().Format(formatJour), n)
}

func listerRendezVous(db *sql.DB, q string, args ...any) ([]RendezVous, error) {
	rows, err := db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	res := []RendezVous{}
	for rows.Next() {
		var r RendezVous
		var c communs
		cibles := append([]any{&r.ID, &r.Debut, &r.Duree, &r.Motif, &r.Statut, &r.CreePar, &r.ModifiePar, &r.Teleconsultation, &r.Prix},
			c.cibles(&r.Patient, &r.Orientation, &r.Noms)...)
		if err := rows.Scan(cibles...); err != nil {
			return nil, err
		}
		c.completer(&r.Patient)
		res = append(res, r)
	}
	return res, rows.Err()
}

// LireRendezVous renvoie un rendez-vous.
func LireRendezVous(db *sql.DB, id int64) (*RendezVous, error) {
	l, err := listerRendezVous(db, `SELECT x.id, x.debut, x.duree, x.motif, x.statut, x.cree_par, x.modifie_par, x.teleconsultation, x.prix, `+
		colonnesCommunes+` FROM rendez_vous x `+jointures+` WHERE x.id = ?`, id)
	if err != nil {
		return nil, err
	}
	if len(l) == 0 {
		return nil, ErrIntrouvable
	}
	return &l[0], nil
}

// ChangerStatutRendezVous annule un rendez-vous, le note « absent », ou le
// remet « prévu » après une erreur. Le statut « arrivé » est posé par
// EnregistrerArrivee.
func ChangerStatutRendezVous(db *sql.DB, id int64, statut, auteur string) error {
	r, err := LireRendezVous(db, id)
	if err != nil {
		return err
	}
	switch {
	case r.Statut == "arrive":
		return ErreurSaisie("Le patient est déjà arrivé : ce rendez-vous ne peut plus changer.")
	case statut == "annule" || statut == "absent":
		if r.Statut != "prevu" {
			return ErreurSaisie("Seul un rendez-vous prévu peut être annulé ou noté absent.")
		}
	case statut == "prevu":
		if r.Statut == "prevu" {
			return nil
		}
		debut, _ := time.ParseInLocation(formatHeure, r.Debut, time.Local)
		n := NouveauRendezVous{PatientID: r.Patient.ID, Debut: r.Debut, Duree: r.Duree, Orientation: r.Orientation}
		if err := conflit(db, n, debut, debut.Add(time.Duration(r.Duree)*time.Minute)); err != nil {
			return err
		}
	default:
		return ErreurSaisie("Statut inconnu.")
	}
	_, err = db.Exec(`UPDATE rendez_vous SET statut = ?, modifie_le = ?, modifie_par = ? WHERE id = ?`,
		statut, horodatage(), auteur, id)
	return err
}

func horodatage() string { return maintenant().UTC().Format(time.RFC3339) }
