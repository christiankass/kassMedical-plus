// Package accueil gère les rendez-vous et la file d'attente : le patient
// prend rendez-vous, arrive, est orienté vers un médecin ou un service,
// passe en consultation puis sort.
//
// Les heures sont celles de l'ordinateur de la clinique (heure locale),
// car le serveur tourne dans la clinique.
package accueil

import (
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/christiankass/kassmedical-plus/internal/parametres"
	"github.com/christiankass/kassmedical-plus/internal/patients"
	"github.com/christiankass/kassmedical-plus/internal/roles"
)

// ErreurSaisie est une erreur due à la saisie, montrable telle quelle.
type ErreurSaisie = parametres.ErreurSaisie

// ErrIntrouvable signale un rendez-vous ou un passage inconnu.
var ErrIntrouvable = errors.New("introuvable")

// maintenant est remplacée dans les tests.
var maintenant = time.Now

const (
	formatJour  = "2006-01-02"
	formatHeure = "2006-01-02T15:04"
)

// Orientation dit vers qui ou quoi le patient est dirigé. Il faut au
// moins un médecin ou un service.
type Orientation struct {
	MedecinID          *int64 `json:"medecinId"`
	ServiceID          *int64 `json:"serviceId"`
	SalleID            *int64 `json:"salleId"`
	TypeConsultationID *int64 `json:"typeConsultationId"`
}

// Noms sont les noms lisibles d'une orientation.
type Noms struct {
	Medecin          string `json:"medecin"`
	Service          string `json:"service"`
	Salle            string `json:"salle"`
	TypeConsultation string `json:"typeConsultation"`
}

// verifier contrôle que chaque élément choisi existe et est actif, et
// renvoie le prix du type de consultation (0 s'il n'y en a pas).
func (o Orientation) verifier(db *sql.DB) (int64, error) {
	if o.MedecinID == nil && o.ServiceID == nil {
		return 0, ErreurSaisie("Choisissez un médecin ou un service.")
	}
	if o.MedecinID != nil {
		var role string
		var actif bool
		err := db.QueryRow(`SELECT role, actif FROM utilisateurs WHERE id = ?`, *o.MedecinID).Scan(&role, &actif)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && (!actif || roles.Role(role) != roles.Medecin)) {
			return 0, ErreurSaisie("Choisissez un médecin dans la liste.")
		}
		if err != nil {
			return 0, err
		}
	}
	for _, c := range []struct {
		id      *int64
		table   string
		message string
	}{
		{o.ServiceID, "services", "Choisissez un service actif dans la liste."},
		{o.SalleID, "salles", "Choisissez une salle active dans la liste."},
	} {
		if c.id == nil {
			continue
		}
		if ok, err := actif(db, c.table, *c.id); err != nil {
			return 0, err
		} else if !ok {
			return 0, ErreurSaisie(c.message)
		}
	}
	if o.TypeConsultationID == nil {
		return 0, nil
	}
	var prix int64
	var ok bool
	err := db.QueryRow(`SELECT prix, actif FROM types_consultation WHERE id = ?`, *o.TypeConsultationID).Scan(&prix, &ok)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !ok) {
		return 0, ErreurSaisie("Choisissez un type de consultation actif dans la liste.")
	}
	return prix, err
}

func actif(db *sql.DB, table string, id int64) (bool, error) {
	var ok bool
	err := db.QueryRow(`SELECT actif FROM `+table+` WHERE id = ?`, id).Scan(&ok)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return ok, err
}

// Personne est un membre du personnel proposé dans les listes.
type Personne struct {
	ID         int64  `json:"id"`
	NomComplet string `json:"nomComplet"`
}

// Medecins renvoie les médecins actifs de la clinique.
func Medecins(db *sql.DB) ([]Personne, error) {
	rows, err := db.Query(`SELECT id, nom_complet FROM utilisateurs WHERE role = ? AND actif = 1
		ORDER BY nom_complet COLLATE NOCASE`, string(roles.Medecin))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	res := []Personne{}
	for rows.Next() {
		var p Personne
		if err := rows.Scan(&p.ID, &p.NomComplet); err != nil {
			return nil, err
		}
		res = append(res, p)
	}
	return res, rows.Err()
}

// patientActif vérifie que le patient existe et que son dossier est actif.
func patientActif(db *sql.DB, id int64) error {
	var ok bool
	err := db.QueryRow(`SELECT actif FROM patients WHERE id = ?`, id).Scan(&ok)
	if errors.Is(err, sql.ErrNoRows) {
		return ErreurSaisie("Choisissez un patient dans la liste.")
	}
	if err == nil && !ok {
		return ErreurSaisie("Le dossier de ce patient est désactivé. Réactivez-le d'abord.")
	}
	return err
}

func motif(m string) (string, error) {
	m = strings.Join(strings.Fields(m), " ")
	if utf8.RuneCountInString(m) > 200 {
		return "", ErreurSaisie("Le motif est trop long (200 caractères au maximum).")
	}
	return m, nil
}

// Colonnes communes aux rendez-vous et aux passages : patient et noms de
// l'orientation. L'alias de la table principale est « x ».
const jointures = `
	JOIN patients p ON p.id = x.patient_id
	LEFT JOIN utilisateurs u ON u.id = x.medecin_id
	LEFT JOIN services s ON s.id = x.service_id
	LEFT JOIN salles sa ON sa.id = x.salle_id
	LEFT JOIN types_consultation t ON t.id = x.type_consultation_id`

const colonnesCommunes = `x.patient_id, p.numero, p.nom, p.post_nom, p.prenom, p.sexe, p.date_naissance,
	p.telephone1, x.medecin_id, x.service_id, x.salle_id, x.type_consultation_id,
	coalesce(u.nom_complet, ''), coalesce(s.nom, ''), coalesce(sa.nom, ''), coalesce(t.nom, '')`

// Patient résume le patient sur une ligne d'agenda ou de file.
type Patient struct {
	ID         int64  `json:"id"`
	Numero     string `json:"numero"`
	NomComplet string `json:"nomComplet"`
	Sexe       string `json:"sexe"`
	Age        int    `json:"age"` // -1 si inconnu
	Telephone  string `json:"telephone"`
}

// communs reçoit les colonnes communes lors d'un Scan.
type communs struct {
	nom, postNom, prenom, naissance string
}

func (c *communs) cibles(p *Patient, o *Orientation, n *Noms) []any {
	return []any{&p.ID, &p.Numero, &c.nom, &c.postNom, &c.prenom, &p.Sexe, &c.naissance, &p.Telephone,
		&o.MedecinID, &o.ServiceID, &o.SalleID, &o.TypeConsultationID,
		&n.Medecin, &n.Service, &n.Salle, &n.TypeConsultation}
}

func (c *communs) completer(p *Patient) {
	i := patients.Identite{Nom: c.nom, PostNom: c.postNom, Prenom: c.prenom, DateNaissance: c.naissance}
	p.NomComplet = i.NomComplet()
	p.Age = i.Age(maintenant())
}
