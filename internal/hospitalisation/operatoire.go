package hospitalisation

import (
	"database/sql"
	"errors"
	"regexp"
	"time"
)

// Le compte rendu opératoire est rédigé par un médecin dans le séjour.
// Il se corrige tant que le séjour est en cours. Les modèles évitent de
// réécrire le déroulement des interventions courantes.

// Anesthesies sont les types d'anesthésie proposés (on peut en écrire un
// autre).
var Anesthesies = []string{"Anesthésie générale", "Rachianesthésie", "Péridurale", "Anesthésie locorégionale",
	"Anesthésie locale", "Sédation"}

// CompteRendu est un compte rendu opératoire.
type CompteRendu struct {
	ID             int64   `json:"id"`
	SejourID       int64   `json:"sejourId"`
	DateOperation  string  `json:"dateOperation"`
	HeureDebut     string  `json:"heureDebut"`
	HeureFin       string  `json:"heureFin"`
	ChirurgienID   int64   `json:"chirurgienId"`
	Chirurgien     string  `json:"chirurgien"`
	Aides          string  `json:"aides"`
	Anesthesiste   string  `json:"anesthesiste"`
	Instrumentiste string  `json:"instrumentiste"`
	Indication     string  `json:"indication"`
	Acte           string  `json:"acte"`
	Anesthesie     string  `json:"anesthesie"`
	Deroulement    string  `json:"deroulement"`
	Suites         string  `json:"suites"`
	CreeLe         string  `json:"creeLe"`
	CreePar        string  `json:"creePar"`
	ModifieLe      *string `json:"modifieLe"`
	ModifiePar     string  `json:"modifiePar"`
}

var reHeureCR = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

// verifier nettoie et contrôle un compte rendu saisi.
func (c *CompteRendu) verifier(db *sql.DB, admis string) error {
	d, err := lireDate("La date de l'intervention", c.DateOperation)
	if err != nil {
		return err
	}
	if d.After(maintenant()) {
		return ErreurSaisie("La date de l'intervention ne peut pas être dans le futur.")
	}
	if a, err := time.Parse(time.RFC3339, admis); err == nil && d.Format(time.DateOnly) < jourLocal(a.AddDate(0, 0, -2)) {
		return ErreurSaisie("L'intervention doit avoir eu lieu pendant le séjour.")
	}
	for _, h := range []*string{&c.HeureDebut, &c.HeureFin} {
		if *h != "" && !reHeureCR.MatchString(*h) {
			return ErreurSaisie("Écrivez les heures comme ceci : 08:30.")
		}
	}
	if err := medecinActif(db, c.ChirurgienID); err != nil {
		return ErreurSaisie("Choisissez le chirurgien dans la liste.")
	}
	courts := []struct {
		champ string
		v     *string
		min   int
		max   int
	}{
		{"Les aides opératoires", &c.Aides, 0, 200},
		{"L'anesthésiste", &c.Anesthesiste, 0, 120},
		{"L'instrumentiste", &c.Instrumentiste, 0, 120},
		{"L'acte réalisé", &c.Acte, 1, 300},
		{"Le type d'anesthésie", &c.Anesthesie, 1, 80},
	}
	for _, x := range courts {
		if *x.v, err = texte(x.champ, *x.v, x.min, x.max); err != nil {
			return err
		}
	}
	longs := []struct {
		champ string
		v     *string
		max   int
		oblig bool
	}{
		{"L'indication", &c.Indication, 1000, true},
		{"Le déroulement", &c.Deroulement, 6000, true},
		{"Les suites et consignes", &c.Suites, 2000, false},
	}
	for _, x := range longs {
		if *x.v, err = texteLong(x.champ, *x.v, x.max); err != nil {
			return err
		}
		if x.oblig && *x.v == "" {
			return ErreurSaisie(x.champ + " est obligatoire.")
		}
	}
	return nil
}

// EnregistrerCompteRendu crée (id = 0) ou corrige un compte rendu.
func EnregistrerCompteRendu(db *sql.DB, sejourID, id int64, c CompteRendu, auteur string) (*CompteRendu, error) {
	if id != 0 {
		avant, err := LireCompteRendu(db, id)
		if err != nil {
			return nil, err
		}
		sejourID = avant.SejourID
	}
	_, admis, err := enCours(db, sejourID)
	if err != nil {
		return nil, err
	}
	if err := c.verifier(db, admis); err != nil {
		return nil, err
	}
	now := horodatage()
	if id == 0 {
		res, err := db.Exec(`INSERT INTO comptes_rendus_operatoires (sejour_id, date_operation, heure_debut, heure_fin,
			chirurgien_id, aides, anesthesiste, instrumentiste, indication, acte, anesthesie, deroulement, suites, cree_le, cree_par)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, sejourID, c.DateOperation, c.HeureDebut, c.HeureFin,
			c.ChirurgienID, c.Aides, c.Anesthesiste, c.Instrumentiste, c.Indication, c.Acte, c.Anesthesie, c.Deroulement,
			c.Suites, now, auteur)
		if err != nil {
			return nil, err
		}
		id, _ = res.LastInsertId()
	} else if _, err := db.Exec(`UPDATE comptes_rendus_operatoires SET date_operation = ?, heure_debut = ?, heure_fin = ?,
		chirurgien_id = ?, aides = ?, anesthesiste = ?, instrumentiste = ?, indication = ?, acte = ?, anesthesie = ?,
		deroulement = ?, suites = ?, modifie_le = ?, modifie_par = ? WHERE id = ?`, c.DateOperation, c.HeureDebut, c.HeureFin,
		c.ChirurgienID, c.Aides, c.Anesthesiste, c.Instrumentiste, c.Indication, c.Acte, c.Anesthesie, c.Deroulement,
		c.Suites, now, auteur, id); err != nil {
		return nil, err
	}
	return LireCompteRendu(db, id)
}

const colonnesCR = `c.id, c.sejour_id, c.date_operation, c.heure_debut, c.heure_fin, c.chirurgien_id, u.nom_complet, c.aides,
	c.anesthesiste, c.instrumentiste, c.indication, c.acte, c.anesthesie, c.deroulement, c.suites, c.cree_le, c.cree_par,
	c.modifie_le, c.modifie_par FROM comptes_rendus_operatoires c JOIN utilisateurs u ON u.id = c.chirurgien_id `

func listerCR(db *sql.DB, fin string, args ...any) ([]CompteRendu, error) {
	rows, err := db.Query(`SELECT `+colonnesCR+fin, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	res := []CompteRendu{}
	for rows.Next() {
		var c CompteRendu
		if err := rows.Scan(&c.ID, &c.SejourID, &c.DateOperation, &c.HeureDebut, &c.HeureFin, &c.ChirurgienID, &c.Chirurgien,
			&c.Aides, &c.Anesthesiste, &c.Instrumentiste, &c.Indication, &c.Acte, &c.Anesthesie, &c.Deroulement, &c.Suites,
			&c.CreeLe, &c.CreePar, &c.ModifieLe, &c.ModifiePar); err != nil {
			return nil, err
		}
		res = append(res, c)
	}
	return res, rows.Err()
}

// LireCompteRendu renvoie un compte rendu opératoire.
func LireCompteRendu(db *sql.DB, id int64) (*CompteRendu, error) {
	l, err := listerCR(db, `WHERE c.id = ?`, id)
	if err != nil {
		return nil, err
	}
	if len(l) == 0 {
		return nil, ErrIntrouvable
	}
	return &l[0], nil
}

// ComptesRendus renvoie les comptes rendus d'un séjour, le plus récent
// d'abord.
func ComptesRendus(db *sql.DB, sejourID int64) ([]CompteRendu, error) {
	return listerCR(db, `WHERE c.sejour_id = ? ORDER BY c.date_operation DESC, c.id DESC`, sejourID)
}

// Modele est un modèle de compte rendu opératoire.
type Modele struct {
	ID          int64  `json:"id"`
	Nom         string `json:"nom"`
	Indication  string `json:"indication"`
	Acte        string `json:"acte"`
	Anesthesie  string `json:"anesthesie"`
	Deroulement string `json:"deroulement"`
	Suites      string `json:"suites"`
	ModifieLe   string `json:"modifieLe"`
	ModifiePar  string `json:"modifiePar"`
}

// EnregistrerModele crée un modèle, ou remplace celui qui porte le même
// nom.
func EnregistrerModele(db *sql.DB, m Modele, auteur string) (*Modele, error) {
	var err error
	if m.Nom, err = texte("Le nom du modèle", m.Nom, 1, 80); err != nil {
		return nil, err
	}
	if m.Acte, err = texte("L'acte", m.Acte, 0, 300); err != nil {
		return nil, err
	}
	if m.Anesthesie, err = texte("L'anesthésie", m.Anesthesie, 0, 80); err != nil {
		return nil, err
	}
	for _, x := range []struct {
		champ string
		v     *string
		max   int
	}{{"L'indication", &m.Indication, 1000}, {"Le déroulement", &m.Deroulement, 6000}, {"Les suites", &m.Suites, 2000}} {
		if *x.v, err = texteLong(x.champ, *x.v, x.max); err != nil {
			return nil, err
		}
	}
	if m.Deroulement == "" {
		return nil, ErreurSaisie("Écrivez le déroulement avant d'enregistrer le modèle.")
	}
	if _, err := db.Exec(`INSERT INTO modeles_operatoires (nom, indication, acte, anesthesie, deroulement, suites, modifie_le, modifie_par)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT (nom) DO UPDATE SET indication = excluded.indication, acte = excluded.acte,
		anesthesie = excluded.anesthesie, deroulement = excluded.deroulement, suites = excluded.suites,
		modifie_le = excluded.modifie_le, modifie_par = excluded.modifie_par`,
		m.Nom, m.Indication, m.Acte, m.Anesthesie, m.Deroulement, m.Suites, horodatage(), auteur); err != nil {
		return nil, err
	}
	l, err := listerModeles(db, `WHERE nom = ?`, m.Nom)
	if err != nil {
		return nil, err
	}
	if len(l) == 0 {
		return nil, errors.New("modèle introuvable après enregistrement")
	}
	return &l[0], nil
}

// Modeles renvoie les modèles de compte rendu, par nom.
func Modeles(db *sql.DB) ([]Modele, error) {
	return listerModeles(db, `ORDER BY nom COLLATE NOCASE`)
}

func listerModeles(db *sql.DB, fin string, args ...any) ([]Modele, error) {
	rows, err := db.Query(`SELECT id, nom, indication, acte, anesthesie, deroulement, suites, modifie_le, modifie_par
		FROM modeles_operatoires `+fin, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	res := []Modele{}
	for rows.Next() {
		var m Modele
		if err := rows.Scan(&m.ID, &m.Nom, &m.Indication, &m.Acte, &m.Anesthesie, &m.Deroulement, &m.Suites,
			&m.ModifieLe, &m.ModifiePar); err != nil {
			return nil, err
		}
		res = append(res, m)
	}
	return res, rows.Err()
}
