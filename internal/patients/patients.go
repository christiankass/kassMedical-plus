// Package patients gère le dossier patient : identité, prise en charge
// (privé ou conventionné), partie médicale, constantes et documents.
//
// Un patient n'est jamais effacé : on le désactive.
package patients

import (
	"database/sql"
	"errors"
	"fmt"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/christiankass/kassmedical-plus/internal/parametres"
)

// ErreurSaisie est une erreur due à la saisie, montrable telle quelle.
type ErreurSaisie = parametres.ErreurSaisie

// ErrIntrouvable signale un patient (ou un élément du dossier) inconnu.
var ErrIntrouvable = errors.New("patient introuvable")

// Identite est la partie administrative du dossier, visible par l'accueil.
type Identite struct {
	Nom              string `json:"nom"`
	PostNom          string `json:"postNom"`
	Prenom           string `json:"prenom"`
	Sexe             string `json:"sexe"`          // F ou M
	DateNaissance    string `json:"dateNaissance"` // AAAA-MM-JJ, vide si inconnue
	LieuNaissance    string `json:"lieuNaissance"`
	Nationalite      string `json:"nationalite"`
	Telephone1       string `json:"telephone1"`
	Telephone2       string `json:"telephone2"`
	Telephone3       string `json:"telephone3"`
	Email            string `json:"email"`
	Profession       string `json:"profession"`
	EtatCivil        string `json:"etatCivil"`
	Ville            string `json:"ville"`
	Commune          string `json:"commune"`
	Adresse          string `json:"adresse"`
	ContactNom       string `json:"contactNom"`
	ContactTelephone string `json:"contactTelephone"`
	NumeroFOSA       string `json:"numeroFosa"`
}

// EtatsCivils sont les états civils proposés.
var EtatsCivils = []string{"Célibataire", "Marié(e)", "Union libre", "Divorcé(e)", "Veuf(ve)"}

// Patient est un dossier patient, sans sa partie médicale.
type Patient struct {
	ID     int64  `json:"id"`
	Numero string `json:"numero"`
	// AncienNumero est le numéro du dossier dans l'ancien registre de la
	// clinique, gardé à l'import pour retrouver le patient.
	AncienNumero string `json:"ancienNumero"`
	Identite
	Actif   bool   `json:"actif"`
	CreeLe  string `json:"creeLe"`
	CreePar string `json:"creePar"`
}

// NomComplet renvoie « NOM POST-NOM PRÉNOM » (les anciens dossiers
// saisis en minuscules gardent leur post-nom et prénom tels quels).
func (i Identite) NomComplet() string {
	return strings.Join(strings.Fields(strings.ToUpper(i.Nom)+" "+i.PostNom+" "+i.Prenom), " ")
}

// Age renvoie l'âge en années à la date donnée, ou -1 si la date de
// naissance est inconnue.
func (i Identite) Age(le time.Time) int {
	n, err := time.Parse("2006-01-02", i.DateNaissance)
	if err != nil {
		return -1
	}
	age := le.Year() - n.Year()
	if le.YearDay() < n.YearDay() {
		age--
	}
	return age
}

// nettoyer vérifie et normalise l'identité saisie.
func (i *Identite) nettoyer(aujourdhui time.Time) error {
	champs := []struct {
		nom    string
		valeur *string
		oblig  bool
		max    int
		// majuscules : le texte est enregistré en MAJUSCULES (choix de
		// la clinique : fiches plus lisibles et homogènes). Pas l'e-mail
		// ni l'état civil, qui vient d'une liste.
		majuscules bool
	}{
		{"Le nom", &i.Nom, true, 60, true},
		{"Le post-nom", &i.PostNom, false, 60, true},
		{"Le prénom", &i.Prenom, false, 60, true},
		{"Le lieu de naissance", &i.LieuNaissance, false, 80, true},
		{"La nationalité", &i.Nationalite, false, 60, true},
		{"La profession", &i.Profession, false, 80, true},
		{"L'état civil", &i.EtatCivil, false, 30, false},
		{"La ville", &i.Ville, false, 60, true},
		{"La commune", &i.Commune, false, 60, true},
		{"L'adresse", &i.Adresse, false, 200, true},
		{"Le nom de la personne à prévenir", &i.ContactNom, false, 100, true},
		{"L'autre numéro de dossier", &i.NumeroFOSA, false, 40, true},
		{"L'e-mail", &i.Email, false, 120, false},
	}
	for _, c := range champs {
		v := strings.Join(strings.Fields(*c.valeur), " ")
		if c.majuscules {
			v = strings.ToUpper(v)
		}
		if c.oblig && v == "" {
			return ErreurSaisie(c.nom + " est obligatoire.")
		}
		if utf8.RuneCountInString(v) > c.max {
			return ErreurSaisie(c.nom + " est trop long.")
		}
		*c.valeur = v
	}
	if i.Sexe != "F" && i.Sexe != "M" {
		return ErreurSaisie("Indiquez le sexe du patient.")
	}
	if i.DateNaissance != "" {
		n, err := time.Parse("2006-01-02", i.DateNaissance)
		if err != nil {
			return ErreurSaisie("La date de naissance n'est pas valide.")
		}
		if n.After(aujourdhui) {
			return ErreurSaisie("La date de naissance est dans le futur.")
		}
		if aujourdhui.Year()-n.Year() > 130 {
			return ErreurSaisie("La date de naissance est trop ancienne.")
		}
	}
	for _, t := range []*string{&i.Telephone1, &i.Telephone2, &i.Telephone3, &i.ContactTelephone} {
		v := strings.Join(strings.Fields(*t), " ")
		if v != "" && !telephoneValide.MatchString(v) {
			return ErreurSaisie(fmt.Sprintf("Le téléphone « %s » n'est pas valide : chiffres, espaces et + seulement.", v))
		}
		*t = v
	}
	if i.Email != "" {
		if _, err := mail.ParseAddress(i.Email); err != nil || strings.ContainsAny(i.Email, " <>") {
			return ErreurSaisie("L'adresse e-mail n'est pas valide.")
		}
	}
	return nil
}

var telephoneValide = regexp.MustCompile(`^\+?[0-9 .\-]{6,20}$`)

// chiffres ne garde que les chiffres d'un numéro de téléphone.
func chiffres(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// texteRecherche fabrique le texte sur lequel porte la recherche : noms
// sans accents, numéro du dossier, ancien et autre numéro, et téléphones sans espaces. Les
// numéros sont aussi gardés sans l'indicatif du pays (« 0810000000 »
// retrouve « +243 81 000 0000 »).
func texteRecherche(numero, ancien string, i Identite) string {
	morceaux := []string{parametres.Cle(i.Nom + " " + i.PostNom + " " + i.Prenom), strings.ToLower(numero)}
	if ancien != "" {
		morceaux = append(morceaux, parametres.Cle(ancien))
	}
	if i.NumeroFOSA != "" {
		morceaux = append(morceaux, parametres.Cle(i.NumeroFOSA))
	}
	for _, t := range []string{i.Telephone1, i.Telephone2, i.Telephone3} {
		if c := chiffres(t); c != "" {
			morceaux = append(morceaux, c)
			if len(c) > 9 {
				morceaux = append(morceaux, "0"+c[len(c)-9:])
			}
		}
	}
	return strings.Join(morceaux, " ")
}

// ---------- Création, modification ----------

// Doublon est un patient qui ressemble à celui qu'on enregistre.
type Doublon struct {
	Resume
	Raison string `json:"raison"`
}

// ErrDoublons signale des patients qui ressemblent à celui qu'on veut créer.
type ErrDoublons struct{ Doublons []Doublon }

func (e *ErrDoublons) Error() string { return "doublons possibles" }

// Creer enregistre un nouveau patient et lui donne son numéro. Sauf si
// forcer est vrai, la création est refusée (ErrDoublons) quand un patient
// porte déjà le même nom et la même date de naissance, ou le même
// téléphone.
func Creer(db *sql.DB, i Identite, auteur string, forcer bool) (*Patient, error) {
	maintenant := time.Now()
	if err := i.nettoyer(maintenant); err != nil {
		return nil, err
	}
	if !forcer {
		doublons, err := chercherDoublons(db, i, 0)
		if err != nil {
			return nil, err
		}
		if len(doublons) > 0 {
			return nil, &ErrDoublons{doublons}
		}
	}
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	numero, err := prochainNumero(tx, maintenant.Year())
	if err != nil {
		return nil, err
	}
	m := horodatage(maintenant)
	res, err := tx.Exec(`INSERT INTO patients (numero, nom, post_nom, prenom, sexe, date_naissance, lieu_naissance,
		nationalite, telephone1, telephone2, telephone3, email, profession, etat_civil, ville, commune, adresse,
		contact_nom, contact_telephone, numero_fosa, recherche, cree_le, cree_par, modifie_le)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		numero, i.Nom, i.PostNom, i.Prenom, i.Sexe, i.DateNaissance, i.LieuNaissance, i.Nationalite,
		i.Telephone1, i.Telephone2, i.Telephone3, i.Email, i.Profession, i.EtatCivil, i.Ville, i.Commune, i.Adresse,
		i.ContactNom, i.ContactTelephone, i.NumeroFOSA, texteRecherche(numero, "", i), m, auteur, m)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	// Tout nouveau patient commence « privé ».
	if _, err := tx.Exec(`INSERT INTO prises_en_charge (patient_id, organisme_id, depuis, enregistre_par)
		VALUES (?, NULL, ?, ?)`, id, m, auteur); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return Lire(db, id)
}

// prochainNumero donne le numéro suivant de l'année : KM-2026-00001, …
// ou, pour un site qui a une marque, TS1-2026-00001, …
func prochainNumero(tx *sql.Tx, annee int) (string, error) {
	prefixe, n, err := prochainRang(tx, annee)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s%05d", prefixe, n), nil
}

// prochainRang donne le début des numéros de l'année (KM-2026- ou
// TS1-2026-) et le rang du prochain numéro.
func prochainRang(tx *sql.Tx, annee int) (string, int, error) {
	marque, err := parametres.MarqueSite(tx)
	if err != nil {
		return "", 0, err
	}
	if marque == "" {
		marque = "KM"
	}
	prefixe := fmt.Sprintf("%s-%d-", marque, annee)
	var n sql.NullInt64
	err = tx.QueryRow(`SELECT max(CAST(substr(numero, ?) AS INTEGER)) FROM patients WHERE substr(numero, 1, ?) = ?`,
		len(prefixe)+1, len(prefixe), prefixe).Scan(&n)
	if err != nil {
		return "", 0, err
	}
	return prefixe, int(n.Int64) + 1, nil
}

// Modifier change l'identité d'un patient (le numéro ne change jamais).
func Modifier(db *sql.DB, id int64, i Identite) error {
	if err := i.nettoyer(time.Now()); err != nil {
		return err
	}
	var numero, ancien string
	if err := db.QueryRow(`SELECT numero, ancien_numero FROM patients WHERE id = ?`, id).Scan(&numero, &ancien); errors.Is(err, sql.ErrNoRows) {
		return ErrIntrouvable
	} else if err != nil {
		return err
	}
	_, err := db.Exec(`UPDATE patients SET nom = ?, post_nom = ?, prenom = ?, sexe = ?, date_naissance = ?,
		lieu_naissance = ?, nationalite = ?, telephone1 = ?, telephone2 = ?, telephone3 = ?, email = ?, profession = ?,
		etat_civil = ?, ville = ?, commune = ?, adresse = ?, contact_nom = ?, contact_telephone = ?, numero_fosa = ?,
		recherche = ?, modifie_le = ? WHERE id = ?`,
		i.Nom, i.PostNom, i.Prenom, i.Sexe, i.DateNaissance, i.LieuNaissance, i.Nationalite,
		i.Telephone1, i.Telephone2, i.Telephone3, i.Email, i.Profession, i.EtatCivil, i.Ville, i.Commune, i.Adresse,
		i.ContactNom, i.ContactTelephone, i.NumeroFOSA, texteRecherche(numero, ancien, i), horodatage(time.Now()), id)
	return err
}

// DefinirActif active ou désactive un dossier. Un dossier désactivé
// n'apparaît plus dans les recherches courantes mais reste consultable.
func DefinirActif(db *sql.DB, id int64, actif bool) error {
	res, err := db.Exec(`UPDATE patients SET actif = ?, modifie_le = ? WHERE id = ?`, actif, horodatage(time.Now()), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrIntrouvable
	}
	return nil
}

// ---------- Lecture et recherche ----------

var listeColonnes = strings.Fields(`id numero ancien_numero nom post_nom prenom sexe date_naissance lieu_naissance nationalite
	telephone1 telephone2 telephone3 email profession etat_civil ville commune adresse
	contact_nom contact_telephone numero_fosa actif cree_le cree_par`)

var colonnesPatient = strings.Join(listeColonnes, ", ")

// colonnesP renvoie les colonnes préfixées par « p. » (pour les jointures).
func colonnesP() string { return "p." + strings.Join(listeColonnes, ", p.") }

func scanner(s interface{ Scan(...any) error }) (*Patient, error) {
	var p Patient
	err := s.Scan(&p.ID, &p.Numero, &p.AncienNumero, &p.Nom, &p.PostNom, &p.Prenom, &p.Sexe, &p.DateNaissance, &p.LieuNaissance,
		&p.Nationalite, &p.Telephone1, &p.Telephone2, &p.Telephone3, &p.Email, &p.Profession, &p.EtatCivil,
		&p.Ville, &p.Commune, &p.Adresse, &p.ContactNom, &p.ContactTelephone, &p.NumeroFOSA, &p.Actif,
		&p.CreeLe, &p.CreePar)
	return &p, err
}

// Lire renvoie l'identité d'un patient.
func Lire(db *sql.DB, id int64) (*Patient, error) {
	p, err := scanner(db.QueryRow(`SELECT `+colonnesPatient+` FROM patients WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrIntrouvable
	}
	return p, err
}

// Resume est une ligne de la liste des patients.
type Resume struct {
	ID         int64  `json:"id"`
	Numero     string `json:"numero"`
	NomComplet string `json:"nomComplet"`
	Sexe       string `json:"sexe"`
	Age        int    `json:"age"` // -1 si inconnu
	Telephone  string `json:"telephone"`
	Organisme  string `json:"organisme"` // vide = privé
	Actif      bool   `json:"actif"`
}

func resumer(p *Patient, organisme string) Resume {
	return Resume{ID: p.ID, Numero: p.Numero, NomComplet: p.NomComplet(), Sexe: p.Sexe, Age: p.Age(time.Now()),
		Telephone: p.Telephone1, Organisme: organisme, Actif: p.Actif}
}

// MaxResultats limite le nombre de patients renvoyés par une recherche.
const MaxResultats = 50

// Chercher renvoie les patients dont le nom, le numéro ou un téléphone
// contient tous les mots de q (sans tenir compte des accents). Sans q,
// elle renvoie les derniers patients enregistrés.
func Chercher(db *sql.DB, q string, avecInactifs bool) ([]Resume, error) {
	requete := `SELECT ` + colonnesP() + `, coalesce(o.nom, '')
		FROM patients p
		LEFT JOIN prises_en_charge pc ON pc.id = (SELECT max(id) FROM prises_en_charge WHERE patient_id = p.id)
		LEFT JOIN organismes o ON o.id = pc.organisme_id
		WHERE 1 = 1`
	var args []any
	if !avecInactifs {
		requete += ` AND p.actif = 1`
	}
	for _, mot := range strings.Fields(parametres.Cle(q)) {
		// Un téléphone tapé avec des espaces est découpé en morceaux qui
		// doivent chacun se retrouver ; le « + » de l'indicatif est ignoré.
		mot = strings.TrimLeft(mot, "+")
		if mot == "" {
			continue
		}
		requete += ` AND p.recherche LIKE ? ESCAPE '\'`
		args = append(args, "%"+echapper(mot)+"%")
	}
	requete += ` ORDER BY p.id DESC LIMIT ?`
	args = append(args, MaxResultats)
	rows, err := db.Query(requete, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	res := []Resume{}
	for rows.Next() {
		var (
			p         Patient
			organisme string
		)
		if err := rows.Scan(&p.ID, &p.Numero, &p.AncienNumero, &p.Nom, &p.PostNom, &p.Prenom, &p.Sexe, &p.DateNaissance,
			&p.LieuNaissance, &p.Nationalite, &p.Telephone1, &p.Telephone2, &p.Telephone3, &p.Email, &p.Profession,
			&p.EtatCivil, &p.Ville, &p.Commune, &p.Adresse, &p.ContactNom, &p.ContactTelephone, &p.NumeroFOSA,
			&p.Actif, &p.CreeLe, &p.CreePar, &organisme); err != nil {
			return nil, err
		}
		res = append(res, resumer(&p, organisme))
	}
	return res, rows.Err()
}

// chercherDoublons trouve les patients qui ressemblent à i : même nom
// complet et même date de naissance, ou même téléphone.
func chercherDoublons(db *sql.DB, i Identite, sauf int64) ([]Doublon, error) {
	rows, err := db.Query(`SELECT `+colonnesPatient+` FROM patients WHERE id != ?`, sauf)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cle := parametres.Cle(i.Nom + " " + i.PostNom + " " + i.Prenom)
	tels := map[string]bool{}
	for _, t := range []string{i.Telephone1, i.Telephone2, i.Telephone3} {
		if c := chiffres(t); len(c) >= 6 {
			tels[dernierNeuf(c)] = true
		}
	}
	var res []Doublon
	for rows.Next() {
		p, err := scanner(rows)
		if err != nil {
			return nil, err
		}
		raison := ""
		if parametres.Cle(p.Nom+" "+p.PostNom+" "+p.Prenom) == cle && (i.DateNaissance == "" || p.DateNaissance == "" || p.DateNaissance == i.DateNaissance) {
			raison = "même nom"
			if i.DateNaissance != "" && p.DateNaissance == i.DateNaissance {
				raison = "même nom et même date de naissance"
			}
		}
		for _, t := range []string{p.Telephone1, p.Telephone2, p.Telephone3} {
			if c := chiffres(t); len(c) >= 6 && tels[dernierNeuf(c)] {
				raison = "même téléphone"
			}
		}
		if raison != "" {
			res = append(res, Doublon{Resume: resumer(p, ""), Raison: raison})
		}
	}
	return res, rows.Err()
}

// dernierNeuf garde les 9 derniers chiffres : un même numéro écrit avec
// ou sans indicatif du pays est reconnu.
func dernierNeuf(c string) string {
	if len(c) > 9 {
		return c[len(c)-9:]
	}
	return c
}

func echapper(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func horodatage(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// Requeteur est une base ou une transaction.
type Requeteur interface {
	QueryRow(string, ...any) *sql.Row
	Exec(string, ...any) (sql.Result, error)
}

// RecalculerRecherche refait le texte de recherche d'un patient, après
// une modification venue d'un autre site du groupe.
func RecalculerRecherche(q Requeteur, id int64) error {
	p, err := scanner(q.QueryRow(`SELECT `+colonnesPatient+` FROM patients WHERE id = ?`, id))
	if err != nil {
		return err
	}
	_, err = q.Exec(`UPDATE patients SET recherche = ? WHERE id = ?`, texteRecherche(p.Numero, p.AncienNumero, p.Identite), id)
	return err
}
