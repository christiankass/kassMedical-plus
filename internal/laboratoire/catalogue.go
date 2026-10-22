// Package laboratoire gère le laboratoire et l'imagerie : le catalogue
// des examens de la clinique, la file des demandes envoyées par les
// médecins, la prise en charge avec un numéro de laboratoire, la saisie
// et la validation des résultats, et le compte rendu d'imagerie avec
// ses images.
//
// Les examens d'une même consultation forment un « bon » : un numéro,
// une étiquette, un prélèvement, une fiche de résultats.
package laboratoire

import (
	"database/sql"
	"errors"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/christiankass/kassmedical-plus/internal/parametres"
)

// ErreurSaisie est une erreur due à la saisie, montrable telle quelle.
type ErreurSaisie = parametres.ErreurSaisie

// ErrIntrouvable signale un examen, une analyse ou un bon inconnus.
var ErrIntrouvable = errors.New("introuvable")

// maintenant est remplacée dans les tests.
var maintenant = time.Now

func horodatage() string { return maintenant().UTC().Format(time.RFC3339) }

// Examen est un examen du catalogue de la clinique.
type Examen struct {
	ID         int64       `json:"id"`
	Type       string      `json:"type"` // labo, imagerie
	Code       string      `json:"code"`
	Libelle    string      `json:"libelle"`
	Famille    string      `json:"famille"`
	Prix       int64       `json:"prix"`
	Actif      bool        `json:"actif"`
	Parametres []Parametre `json:"parametres"`
}

// Parametre est ce que l'on mesure pour un examen.
type Parametre struct {
	Nom   string   `json:"nom"`
	Unite string   `json:"unite"`
	Min   *float64 `json:"min"` // valeurs normales ; nil : pas de borne
	Max   *float64 `json:"max"`
	// Choix sont les réponses possibles ; vide : chiffre (avec Min ou
	// Max) ou texte libre.
	Choix  []string `json:"choix"`
	Normal string   `json:"normal"` // la réponse normale parmi Choix
}

// Normale écrit les valeurs normales comme sur une fiche de résultats :
// « 12 – 16 », « < 40 », « > 0,40 », « Négatif ».
func (p Parametre) Normale() string {
	switch {
	case len(p.Choix) > 0:
		return p.Normal
	case p.Min != nil && p.Max != nil:
		return Nombre(*p.Min) + " – " + Nombre(*p.Max)
	case p.Max != nil:
		return "< " + Nombre(*p.Max)
	case p.Min != nil:
		return "> " + Nombre(*p.Min)
	}
	return ""
}

// Nombre écrit un nombre à la française : 0,7 ; 150.
func Nombre(f float64) string {
	return strings.ReplaceAll(strconv.FormatFloat(f, 'f', -1, 64), ".", ",")
}

// lireNombre lit « 1,25 » ou « 1.25 ».
func lireNombre(s string) (float64, bool) {
	s = strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(s), " ", ""), ",", ".")
	f, err := strconv.ParseFloat(s, 64)
	return f, err == nil && !math.IsNaN(f) && !math.IsInf(f, 0)
}

// Catalogue renvoie les examens d'un type (labo ou imagerie ; vide : les
// deux), triés par famille puis par nom, avec leurs paramètres.
func Catalogue(db *sql.DB, t string, inactifs bool) ([]Examen, error) {
	requete := `SELECT id, type, code, libelle, famille, prix, actif FROM examens WHERE (?1 = '' OR type = ?1)`
	if !inactifs {
		requete += ` AND actif = 1`
	}
	rows, err := db.Query(requete+` ORDER BY type DESC,
		(SELECT min(e2.id) FROM examens e2 WHERE e2.type = examens.type AND e2.famille = examens.famille), id`, t)
	if err != nil {
		return nil, err
	}
	res := []Examen{}
	index := map[int64]int{}
	for rows.Next() {
		var e Examen
		if err := rows.Scan(&e.ID, &e.Type, &e.Code, &e.Libelle, &e.Famille, &e.Prix, &e.Actif); err != nil {
			rows.Close()
			return nil, err
		}
		e.Parametres = []Parametre{}
		index[e.ID] = len(res)
		res = append(res, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	params, err := tousParametres(db)
	if err != nil {
		return nil, err
	}
	for id, l := range params {
		if i, ok := index[id]; ok {
			res[i].Parametres = l
		}
	}
	return res, nil
}

func tousParametres(db *sql.DB) (map[int64][]Parametre, error) {
	rows, err := db.Query(`SELECT examen_id, nom, unite, min, max, choix, normal FROM parametres_examen ORDER BY examen_id, ordre`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	res := map[int64][]Parametre{}
	for rows.Next() {
		var id int64
		var p Parametre
		var choix string
		if err := rows.Scan(&id, &p.Nom, &p.Unite, &p.Min, &p.Max, &choix, &p.Normal); err != nil {
			return nil, err
		}
		p.Choix = decouperChoix(choix)
		res[id] = append(res[id], p)
	}
	return res, rows.Err()
}

func parametresDe(q interface {
	Query(string, ...any) (*sql.Rows, error)
}, examenID int64) ([]Parametre, error) {
	rows, err := q.Query(`SELECT nom, unite, min, max, choix, normal FROM parametres_examen WHERE examen_id = ? ORDER BY ordre`, examenID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	res := []Parametre{}
	for rows.Next() {
		var p Parametre
		var choix string
		if err := rows.Scan(&p.Nom, &p.Unite, &p.Min, &p.Max, &choix, &p.Normal); err != nil {
			return nil, err
		}
		p.Choix = decouperChoix(choix)
		res = append(res, p)
	}
	return res, rows.Err()
}

func decouperChoix(s string) []string {
	res := []string{}
	for _, c := range strings.Split(s, "|") {
		if c = strings.TrimSpace(c); c != "" {
			res = append(res, c)
		}
	}
	return res
}

// TrouverExamen renvoie l'examen actif de type t ayant ce code.
func TrouverExamen(db *sql.DB, t, code string) (*Examen, error) {
	var e Examen
	err := db.QueryRow(`SELECT id, type, code, libelle, famille, prix, actif FROM examens WHERE type = ? AND code = ? AND actif = 1`,
		t, code).Scan(&e.ID, &e.Type, &e.Code, &e.Libelle, &e.Famille, &e.Prix, &e.Actif)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrIntrouvable
	}
	return &e, err
}

var codeValide = regexp.MustCompile(`^[A-Z0-9][A-Z0-9-]{0,19}$`)

// EnregistrerExamen ajoute un examen au catalogue (ID 0) ou le modifie.
// Ses paramètres sont remplacés : les résultats déjà rendus n'en
// dépendent pas.
func EnregistrerExamen(db *sql.DB, e Examen) (*Examen, error) {
	if e.Type != "labo" && e.Type != "imagerie" {
		return nil, ErreurSaisie("Choisissez laboratoire ou imagerie.")
	}
	e.Code = strings.ToUpper(strings.TrimSpace(e.Code))
	e.Libelle = strings.Join(strings.Fields(e.Libelle), " ")
	e.Famille = strings.Join(strings.Fields(e.Famille), " ")
	switch {
	case !codeValide.MatchString(e.Code):
		return nil, ErreurSaisie("Le code s'écrit en majuscules, chiffres et tirets (20 caractères au maximum), par exemple NFS ou ECHO-ABDO.")
	case e.Libelle == "":
		return nil, ErreurSaisie("Écrivez le nom de l'examen.")
	case utf8.RuneCountInString(e.Libelle) > 200 || utf8.RuneCountInString(e.Famille) > 60:
		return nil, ErreurSaisie("Le nom ou la famille est trop long.")
	case e.Prix < 0 || e.Prix > 1_000_000_000:
		return nil, ErreurSaisie("Le prix doit être un nombre positif.")
	case len(e.Parametres) > 40:
		return nil, ErreurSaisie("40 paramètres au maximum par examen.")
	}
	vus := map[string]bool{}
	for i := range e.Parametres {
		p := &e.Parametres[i]
		p.Nom = strings.Join(strings.Fields(p.Nom), " ")
		p.Unite = strings.TrimSpace(p.Unite)
		p.Normal = strings.TrimSpace(p.Normal)
		choix := []string{}
		for _, c := range p.Choix {
			if c = strings.Join(strings.Fields(c), " "); c != "" && !strings.Contains(c, "|") {
				choix = append(choix, c)
			}
		}
		p.Choix = choix
		switch {
		case p.Nom == "":
			return nil, ErreurSaisie("Chaque paramètre doit avoir un nom.")
		case vus[parametres.Cle(p.Nom)]:
			return nil, ErreurSaisie("Le paramètre « " + p.Nom + " » est écrit deux fois.")
		case utf8.RuneCountInString(p.Nom) > 80 || utf8.RuneCountInString(p.Unite) > 30:
			return nil, ErreurSaisie("Le nom ou l'unité du paramètre « " + p.Nom + " » est trop long.")
		case p.Min != nil && p.Max != nil && *p.Min > *p.Max:
			return nil, ErreurSaisie("Pour « " + p.Nom + " », la valeur normale basse dépasse la haute.")
		case len(p.Choix) > 0 && (p.Min != nil || p.Max != nil):
			return nil, ErreurSaisie("« " + p.Nom + " » a des réponses au choix : il n'a pas de valeurs normales chiffrées.")
		case p.Normal != "" && !contient(p.Choix, p.Normal):
			return nil, ErreurSaisie("Pour « " + p.Nom + " », la réponse normale doit être une des réponses proposées.")
		}
		vus[parametres.Cle(p.Nom)] = true
	}
	if e.Type == "imagerie" {
		// L'imagerie se rend par un compte rendu et des images.
		e.Parametres = []Parametre{}
	}

	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var pris int64
	err = tx.QueryRow(`SELECT id FROM examens WHERE type = ? AND code = ? AND id != ?`, e.Type, e.Code, e.ID).Scan(&pris)
	if err == nil {
		return nil, ErreurSaisie("Le code " + e.Code + " est déjà pris par un autre examen.")
	} else if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if e.ID == 0 {
		res, err := tx.Exec(`INSERT INTO examens (type, code, libelle, famille, prix, actif) VALUES (?, ?, ?, ?, ?, ?)`,
			e.Type, e.Code, e.Libelle, e.Famille, e.Prix, e.Actif)
		if err != nil {
			return nil, err
		}
		e.ID, _ = res.LastInsertId()
	} else {
		var ancienType string
		if err := tx.QueryRow(`SELECT type FROM examens WHERE id = ?`, e.ID).Scan(&ancienType); errors.Is(err, sql.ErrNoRows) {
			return nil, ErrIntrouvable
		} else if err != nil {
			return nil, err
		}
		if ancienType != e.Type {
			return nil, ErreurSaisie("Un examen ne change pas de type (laboratoire ou imagerie).")
		}
		if _, err := tx.Exec(`UPDATE examens SET code = ?, libelle = ?, famille = ?, prix = ?, actif = ? WHERE id = ?`,
			e.Code, e.Libelle, e.Famille, e.Prix, e.Actif, e.ID); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(`DELETE FROM parametres_examen WHERE examen_id = ?`, e.ID); err != nil {
			return nil, err
		}
	}
	for i, p := range e.Parametres {
		if _, err := tx.Exec(`INSERT INTO parametres_examen (examen_id, nom, unite, min, max, choix, normal, ordre)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, e.ID, p.Nom, p.Unite, p.Min, p.Max, strings.Join(p.Choix, "|"), p.Normal, i+1); err != nil {
			return nil, err
		}
	}
	return &e, tx.Commit()
}

func contient(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}
