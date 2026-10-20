package patients

import (
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

// ---------- Prise en charge ----------

// PriseEnCharge dit qui paie : le patient lui-même (privé) ou un
// organisme conventionné.
type PriseEnCharge struct {
	ID                int64  `json:"id"`
	OrganismeID       *int64 `json:"organismeId"` // nil = privé
	Organisme         string `json:"organisme"`
	TauxPriseEnCharge int    `json:"tauxPriseEnCharge"`
	Matricule         string `json:"matricule"`
	Depuis            string `json:"depuis"`
	EnregistrePar     string `json:"enregistrePar"`
}

// PrisesEnCharge renvoie l'historique, la plus récente (l'actuelle) d'abord.
func PrisesEnCharge(db *sql.DB, patientID int64) ([]PriseEnCharge, error) {
	rows, err := db.Query(`SELECT pc.id, pc.organisme_id, coalesce(o.nom, ''), coalesce(o.taux_prise_en_charge, 0),
		pc.matricule, pc.depuis, pc.enregistre_par
		FROM prises_en_charge pc LEFT JOIN organismes o ON o.id = pc.organisme_id
		WHERE pc.patient_id = ? ORDER BY pc.id DESC`, patientID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	res := []PriseEnCharge{}
	for rows.Next() {
		var p PriseEnCharge
		if err := rows.Scan(&p.ID, &p.OrganismeID, &p.Organisme, &p.TauxPriseEnCharge, &p.Matricule, &p.Depuis, &p.EnregistrePar); err != nil {
			return nil, err
		}
		res = append(res, p)
	}
	return res, rows.Err()
}

// ChangerPriseEnCharge enregistre une nouvelle prise en charge. L'ancienne
// est gardée dans l'historique : on n'efface rien.
func ChangerPriseEnCharge(db *sql.DB, patientID int64, organismeID *int64, matricule, auteur string) error {
	if err := existe(db, patientID); err != nil {
		return err
	}
	matricule = strings.Join(strings.Fields(matricule), " ")
	if utf8.RuneCountInString(matricule) > 40 {
		return ErreurSaisie("Le matricule est trop long.")
	}
	if organismeID != nil {
		var actif bool
		err := db.QueryRow(`SELECT actif FROM organismes WHERE id = ?`, *organismeID).Scan(&actif)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && !actif) {
			return ErreurSaisie("Choisissez un organisme actif dans la liste.")
		}
		if err != nil {
			return err
		}
	} else {
		matricule = ""
	}
	_, err := db.Exec(`INSERT INTO prises_en_charge (patient_id, organisme_id, matricule, depuis, enregistre_par)
		VALUES (?, ?, ?, ?, ?)`, patientID, organismeID, matricule, horodatage(time.Now()), auteur)
	return err
}

// ---------- Partie médicale ----------

// InfosMedicales sont les informations médicales durables du patient.
type InfosMedicales struct {
	GroupeSanguin           string `json:"groupeSanguin"`  // A+, O-, …
	Electrophorese          string `json:"electrophorese"` // AA, AS, SS, SC…
	MedecinTraitant         string `json:"medecinTraitant"`
	AntecedentsMedicaux     string `json:"antecedentsMedicaux"`
	AntecedentsChirurgicaux string `json:"antecedentsChirurgicaux"`
	AntecedentsFamiliaux    string `json:"antecedentsFamiliaux"`
	AntecedentsGyneco       string `json:"antecedentsGyneco"`
	ModeDeVie               string `json:"modeDeVie"`
	ModifieLe               string `json:"modifieLe"`
	ModifiePar              string `json:"modifiePar"`
}

// GroupesSanguins et Electrophoreses sont les valeurs proposées.
var (
	GroupesSanguins = []string{"A+", "A-", "B+", "B-", "AB+", "AB-", "O+", "O-"}
	Electrophoreses = []string{"AA", "AS", "AC", "SS", "SC", "CC"}
)

// LireInfosMedicales renvoie les informations médicales (vides si rien
// n'a encore été saisi).
func LireInfosMedicales(db *sql.DB, patientID int64) (InfosMedicales, error) {
	var m InfosMedicales
	err := db.QueryRow(`SELECT groupe_sanguin, electrophorese, medecin_traitant, antecedents_medicaux,
		antecedents_chirurgicaux, antecedents_familiaux, antecedents_gyneco, mode_de_vie, modifie_le, modifie_par
		FROM dossiers_medicaux WHERE patient_id = ?`, patientID).
		Scan(&m.GroupeSanguin, &m.Electrophorese, &m.MedecinTraitant, &m.AntecedentsMedicaux, &m.AntecedentsChirurgicaux,
			&m.AntecedentsFamiliaux, &m.AntecedentsGyneco, &m.ModeDeVie, &m.ModifieLe, &m.ModifiePar)
	if errors.Is(err, sql.ErrNoRows) {
		return m, nil
	}
	return m, err
}

// EnregistrerInfosMedicales remplace les informations médicales.
func EnregistrerInfosMedicales(db *sql.DB, patientID int64, m InfosMedicales, auteur string) error {
	if err := existe(db, patientID); err != nil {
		return err
	}
	if m.GroupeSanguin != "" && !dans(m.GroupeSanguin, GroupesSanguins) {
		return ErreurSaisie("Choisissez le groupe sanguin dans la liste.")
	}
	if m.Electrophorese != "" && !dans(m.Electrophorese, Electrophoreses) {
		return ErreurSaisie("Choisissez le résultat de l'électrophorèse dans la liste.")
	}
	for _, t := range []*string{&m.AntecedentsMedicaux, &m.AntecedentsChirurgicaux, &m.AntecedentsFamiliaux,
		&m.AntecedentsGyneco, &m.ModeDeVie, &m.MedecinTraitant} {
		*t = strings.TrimSpace(*t)
		if utf8.RuneCountInString(*t) > 4000 {
			return ErreurSaisie("Un des textes est trop long (4 000 caractères au maximum).")
		}
	}
	_, err := db.Exec(`INSERT INTO dossiers_medicaux (patient_id, groupe_sanguin, electrophorese, medecin_traitant,
		antecedents_medicaux, antecedents_chirurgicaux, antecedents_familiaux, antecedents_gyneco, mode_de_vie,
		modifie_le, modifie_par) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (patient_id) DO UPDATE SET groupe_sanguin = excluded.groupe_sanguin,
		electrophorese = excluded.electrophorese, medecin_traitant = excluded.medecin_traitant,
		antecedents_medicaux = excluded.antecedents_medicaux, antecedents_chirurgicaux = excluded.antecedents_chirurgicaux,
		antecedents_familiaux = excluded.antecedents_familiaux, antecedents_gyneco = excluded.antecedents_gyneco,
		mode_de_vie = excluded.mode_de_vie, modifie_le = excluded.modifie_le, modifie_par = excluded.modifie_par`,
		patientID, m.GroupeSanguin, m.Electrophorese, m.MedecinTraitant, m.AntecedentsMedicaux, m.AntecedentsChirurgicaux,
		m.AntecedentsFamiliaux, m.AntecedentsGyneco, m.ModeDeVie, horodatage(time.Now()), auteur)
	return err
}

// Allergie est une allergie connue du patient.
type Allergie struct {
	ID        int64  `json:"id"`
	Substance string `json:"substance"`
	Reaction  string `json:"reaction"`
	Gravite   string `json:"gravite"` // legere, moderee, severe
	Actif     bool   `json:"actif"`
	CreeLe    string `json:"creeLe"`
	CreePar   string `json:"creePar"`
}

// Gravites sont les niveaux de gravité d'une allergie.
var Gravites = []string{"legere", "moderee", "severe"}

// Allergies renvoie les allergies, les actives d'abord.
func Allergies(db *sql.DB, patientID int64) ([]Allergie, error) {
	rows, err := db.Query(`SELECT id, substance, reaction, gravite, actif, cree_le, cree_par FROM allergies
		WHERE patient_id = ? ORDER BY actif DESC, id DESC`, patientID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	res := []Allergie{}
	for rows.Next() {
		var a Allergie
		if err := rows.Scan(&a.ID, &a.Substance, &a.Reaction, &a.Gravite, &a.Actif, &a.CreeLe, &a.CreePar); err != nil {
			return nil, err
		}
		res = append(res, a)
	}
	return res, rows.Err()
}

// AjouterAllergie note une allergie.
func AjouterAllergie(db *sql.DB, patientID int64, a Allergie, auteur string) (int64, error) {
	if err := existe(db, patientID); err != nil {
		return 0, err
	}
	a.Substance = strings.Join(strings.Fields(a.Substance), " ")
	a.Reaction = strings.Join(strings.Fields(a.Reaction), " ")
	if a.Substance == "" {
		return 0, ErreurSaisie("Indiquez la substance ou le médicament en cause.")
	}
	if utf8.RuneCountInString(a.Substance) > 100 || utf8.RuneCountInString(a.Reaction) > 200 {
		return 0, ErreurSaisie("Le texte de l'allergie est trop long.")
	}
	if !dans(a.Gravite, Gravites) {
		return 0, ErreurSaisie("Choisissez la gravité : légère, modérée ou sévère.")
	}
	res, err := db.Exec(`INSERT INTO allergies (patient_id, substance, reaction, gravite, cree_le, cree_par)
		VALUES (?, ?, ?, ?, ?, ?)`, patientID, a.Substance, a.Reaction, a.Gravite, horodatage(time.Now()), auteur)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// DefinirAllergieActive retire (ou rétablit) une allergie notée par erreur.
func DefinirAllergieActive(db *sql.DB, patientID, id int64, actif bool) error {
	res, err := db.Exec(`UPDATE allergies SET actif = ? WHERE id = ? AND patient_id = ?`, actif, id, patientID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrIntrouvable
	}
	return nil
}

// ---------- Outils ----------

func existe(db *sql.DB, patientID int64) error {
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM patients WHERE id = ?`, patientID).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return ErrIntrouvable
	}
	return nil
}

func dans(v string, liste []string) bool {
	for _, x := range liste {
		if x == v {
			return true
		}
	}
	return false
}
