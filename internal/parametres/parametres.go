// Package parametres gère le paramétrage d'une clinique : ses coordonnées,
// son logo, ses services, ses salles, ses types de consultation et leurs
// prix, et les organismes qui prennent en charge des patients conventionnés.
//
// Une ligne de paramétrage n'est jamais effacée, seulement désactivée,
// pour que les anciennes factures et consultations restent lisibles.
package parametres

import (
	"database/sql"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/christiankass/kassmedical-plus/internal/pays"
)

// ErreurSaisie est une erreur due à ce que l'utilisateur a saisi. Son
// texte peut lui être montré tel quel.
type ErreurSaisie string

func (e ErreurSaisie) Error() string { return string(e) }

// TailleMaxLogo est la taille maximale d'un logo, en octets.
const TailleMaxLogo = 300 << 10

// typesLogo sont les formats d'image acceptés pour le logo.
var typesLogo = map[string]bool{"image/png": true, "image/jpeg": true, "image/webp": true}

// Coordonnees sont les informations générales de la clinique.
type Coordonnees struct {
	Code              string `json:"code"`
	Nom               string `json:"nom"`
	Pays              string `json:"pays"`
	NomPays           string `json:"nomPays"`
	Monnaie           string `json:"monnaie"`
	MonnaieSecondaire string `json:"monnaieSecondaire"`
	Adresse           string `json:"adresse"`
	Telephone         string `json:"telephone"`
	Logo              bool   `json:"logo"` // vrai si un logo a été envoyé
	// RemiseMax est la remise (en %) que le caissier peut accorder seul.
	RemiseMax int `json:"remiseMax"`
	// AccesDistance : le directeur peut consulter la copie en ligne
	// depuis internet (lecture seule).
	AccesDistance bool `json:"accesDistance"`
	// MedecinsDistance : les médecins peuvent faire leurs téléconsultations
	// depuis chez eux, sur le serveur en ligne.
	MedecinsDistance bool `json:"medecinsDistance"`
	// MarqueSite (TS1, TS2…) est placée devant les numéros des nouveaux
	// dossiers, examens et séjours. Vide : les numéros restent KM-2026-…
	MarqueSite string `json:"marqueSite"`
}

// LireCoordonnees renvoie les coordonnées de la clinique.
func LireCoordonnees(db *sql.DB) (Coordonnees, error) {
	var c Coordonnees
	err := db.QueryRow(`SELECT code, nom, pays, monnaie, monnaie_secondaire, adresse, telephone, logo IS NOT NULL,
		remise_max, acces_distance, medecins_distance, marque_site FROM clinique LIMIT 1`).
		Scan(&c.Code, &c.Nom, &c.Pays, &c.Monnaie, &c.MonnaieSecondaire, &c.Adresse, &c.Telephone, &c.Logo, &c.RemiseMax,
			&c.AccesDistance, &c.MedecinsDistance, &c.MarqueSite)
	if p, ok := pays.Trouver(c.Pays); ok {
		c.NomPays = p.Nom
	}
	return c, err
}

// DefinirPays fixe le pays de la clinique et, avec lui, ses monnaies.
// Réservé à l'administrateur kassMedical+ à la création de la clinique.
func DefinirPays(db *sql.DB, code string) error {
	p, ok := pays.Trouver(code)
	if !ok {
		return ErreurSaisie("Choisissez un pays dans la liste.")
	}
	_, err := db.Exec(`UPDATE clinique SET pays = ?, monnaie = ?, monnaie_secondaire = ?`,
		p.Code, p.Monnaie, p.MonnaieSecondaire)
	return err
}

// ModifierCoordonnees change le nom, l'adresse et le téléphone.
func ModifierCoordonnees(db *sql.DB, nom, adresse, telephone string) error {
	nom, err := texte("Le nom de la clinique", nom, 1, 100)
	if err != nil {
		return err
	}
	if adresse, err = texte("L'adresse", adresse, 0, 200); err != nil {
		return err
	}
	if telephone, err = texte("Le téléphone", telephone, 0, 40); err != nil {
		return err
	}
	_, err = db.Exec(`UPDATE clinique SET nom = ?, adresse = ?, telephone = ?`, nom, adresse, telephone)
	return err
}

// DefinirRemiseMax fixe la remise que le caissier peut accorder seul.
func DefinirRemiseMax(db *sql.DB, pourcentage int) error {
	if pourcentage < 0 || pourcentage > 100 {
		return ErreurSaisie("La remise maximale doit être comprise entre 0 et 100 %.")
	}
	_, err := db.Exec(`UPDATE clinique SET remise_max = ?`, pourcentage)
	return err
}

// DefinirMedecinsDistance autorise ou non les médecins à faire leurs
// téléconsultations depuis chez eux.
func DefinirMedecinsDistance(db *sql.DB, autorise bool) error {
	_, err := db.Exec(`UPDATE clinique SET medecins_distance = ?`, autorise)
	return err
}

// DefinirAccesDistance autorise ou non le directeur à consulter, depuis
// internet, la copie des données gardée sur le serveur en ligne.
func DefinirAccesDistance(db *sql.DB, autorise bool) error {
	_, err := db.Exec(`UPDATE clinique SET acces_distance = ?`, autorise)
	return err
}

// formatMarque : une lettre puis 1 à 4 lettres ou chiffres (TS1, BB2…).
var formatMarque = regexp.MustCompile(`^[A-Z][A-Z0-9]{1,4}$`)

// DefinirMarqueSite fixe la marque du site placée devant les nouveaux
// numéros. Les numéros déjà donnés ne changent pas. Une marque vide
// revient aux numéros sans marque (KM-2026-…).
func DefinirMarqueSite(db *sql.DB, marque string) error {
	marque = strings.ToUpper(strings.TrimSpace(marque))
	if marque != "" && !formatMarque.MatchString(marque) {
		return ErreurSaisie("La marque du site doit commencer par une lettre et compter 2 à 5 lettres ou chiffres, sans espace (par exemple TS1).")
	}
	if marque == "KM" {
		return ErreurSaisie("KM est déjà le début des numéros sans marque : choisissez une autre marque.")
	}
	_, err := db.Exec(`UPDATE clinique SET marque_site = ?`, marque)
	return err
}

// Requeteur est une base ou une transaction.
type Requeteur interface {
	QueryRow(requete string, args ...any) *sql.Row
}

// MarqueSite renvoie la marque du site, vide s'il n'en a pas.
func MarqueSite(q Requeteur) (string, error) {
	var marque string
	err := q.QueryRow(`SELECT marque_site FROM clinique LIMIT 1`).Scan(&marque)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return marque, err
}

// AvecMarque place la marque du site devant un début de numéro
// (L26- devient TS1-L26-).
func AvecMarque(marque, prefixe string) string {
	if marque == "" {
		return prefixe
	}
	return marque + "-" + prefixe
}

// DefinirLogo enregistre le logo. Le format est reconnu d'après le contenu
// du fichier, pas d'après ce que déclare le navigateur. Un logo vide
// retire le logo actuel.
func DefinirLogo(db *sql.DB, image []byte) error {
	if len(image) == 0 {
		_, err := db.Exec(`UPDATE clinique SET logo = NULL, logo_type = ''`)
		return err
	}
	if len(image) > TailleMaxLogo {
		return ErreurSaisie("Le logo est trop lourd : 300 Ko au maximum.")
	}
	t := http.DetectContentType(image)
	if !typesLogo[t] {
		return ErreurSaisie("Le logo doit être une image PNG, JPEG ou WebP.")
	}
	_, err := db.Exec(`UPDATE clinique SET logo = ?, logo_type = ?`, image, t)
	return err
}

// Logo renvoie l'image du logo et son type, ou sql.ErrNoRows s'il n'y en
// a pas.
func Logo(db *sql.DB) ([]byte, string, error) {
	var (
		image []byte
		t     string
	)
	err := db.QueryRow(`SELECT logo, logo_type FROM clinique WHERE logo IS NOT NULL LIMIT 1`).Scan(&image, &t)
	return image, t, err
}

// ---------- Listes de paramétrage ----------

// Service est un service de la clinique (médecine générale, maternité…).
type Service struct {
	ID    int64  `json:"id"`
	Nom   string `json:"nom"`
	Actif bool   `json:"actif"`
}

// Salle est une salle de consultation ou de soins.
type Salle struct {
	ID        int64  `json:"id"`
	Nom       string `json:"nom"`
	ServiceID *int64 `json:"serviceId"`
	Actif     bool   `json:"actif"`
}

// TypeConsultation est un type de consultation avec son prix.
type TypeConsultation struct {
	ID        int64  `json:"id"`
	Nom       string `json:"nom"`
	ServiceID *int64 `json:"serviceId"`
	// Prix en unités de la monnaie principale de la clinique.
	Prix  int64 `json:"prix"`
	Actif bool  `json:"actif"`
}

// Organisme prend en charge des patients conventionnés : une entreprise
// pour ses employés, une mutuelle pour ses membres.
type Organisme struct {
	ID        int64  `json:"id"`
	Nom       string `json:"nom"`
	Type      string `json:"type"` // entreprise, mutuelle ou autre
	Telephone string `json:"telephone"`
	Adresse   string `json:"adresse"`
	// TauxPriseEnCharge est la part de la facture payée par l'organisme,
	// en pourcentage. Le reste est payé par le patient.
	TauxPriseEnCharge int  `json:"tauxPriseEnCharge"`
	Actif             bool `json:"actif"`
}

// Acte est un acte que la caisse ajoute à la main sur une facture
// (pansement, injection, suture…), avec son prix.
type Acte struct {
	ID    int64  `json:"id"`
	Code  string `json:"code"`
	Nom   string `json:"nom"`
	Prix  int64  `json:"prix"`
	Actif bool   `json:"actif"`
}

// Lit est un lit d'hospitalisation. La carte des lits les regroupe par
// service, puis par chambre.
type Lit struct {
	ID        int64  `json:"id"`
	Nom       string `json:"nom"`
	Chambre   string `json:"chambre"`
	ServiceID *int64 `json:"serviceId"`
	// PrixJour est le prix d'une journée d'hospitalisation dans ce lit.
	PrixJour int64 `json:"prixJour"`
	Actif    bool  `json:"actif"`
}

// TypesOrganisme sont les types d'organisme acceptés.
var TypesOrganisme = []string{"entreprise", "mutuelle", "autre"}

// PrixMax limite les prix saisis (protège des fautes de frappe énormes).
const PrixMax = 1_000_000_000

// Tout regroupe le paramétrage complet de la clinique.
type Tout struct {
	Clinique          Coordonnees        `json:"clinique"`
	Services          []Service          `json:"services"`
	Salles            []Salle            `json:"salles"`
	TypesConsultation []TypeConsultation `json:"typesConsultation"`
	Organismes        []Organisme        `json:"organismes"`
	Actes             []Acte             `json:"actes"`
	Lits              []Lit              `json:"lits"`
	TypesOrganisme    []string           `json:"typesOrganisme"`
}

// Lire renvoie tout le paramétrage de la clinique.
func Lire(db *sql.DB) (Tout, error) {
	t := Tout{TypesOrganisme: TypesOrganisme,
		Services: []Service{}, Salles: []Salle{}, TypesConsultation: []TypeConsultation{}, Organismes: []Organisme{}, Actes: []Acte{}, Lits: []Lit{}}
	var err error
	if t.Clinique, err = LireCoordonnees(db); err != nil {
		return t, err
	}
	err = lister(db, `SELECT id, nom, actif FROM services ORDER BY actif DESC, nom COLLATE NOCASE`,
		func(r *sql.Rows) error {
			var s Service
			err := r.Scan(&s.ID, &s.Nom, &s.Actif)
			t.Services = append(t.Services, s)
			return err
		})
	if err != nil {
		return t, err
	}
	err = lister(db, `SELECT id, nom, service_id, actif FROM salles ORDER BY actif DESC, nom COLLATE NOCASE`,
		func(r *sql.Rows) error {
			var s Salle
			err := r.Scan(&s.ID, &s.Nom, &s.ServiceID, &s.Actif)
			t.Salles = append(t.Salles, s)
			return err
		})
	if err != nil {
		return t, err
	}
	err = lister(db, `SELECT id, nom, service_id, prix, actif FROM types_consultation ORDER BY actif DESC, nom COLLATE NOCASE`,
		func(r *sql.Rows) error {
			var c TypeConsultation
			err := r.Scan(&c.ID, &c.Nom, &c.ServiceID, &c.Prix, &c.Actif)
			t.TypesConsultation = append(t.TypesConsultation, c)
			return err
		})
	if err != nil {
		return t, err
	}
	err = lister(db, `SELECT id, nom, type, telephone, adresse, taux_prise_en_charge, actif
		FROM organismes ORDER BY actif DESC, nom COLLATE NOCASE`,
		func(r *sql.Rows) error {
			var o Organisme
			err := r.Scan(&o.ID, &o.Nom, &o.Type, &o.Telephone, &o.Adresse, &o.TauxPriseEnCharge, &o.Actif)
			t.Organismes = append(t.Organismes, o)
			return err
		})
	if err != nil {
		return t, err
	}
	err = lister(db, `SELECT id, code, nom, prix, actif FROM actes ORDER BY actif DESC, nom COLLATE NOCASE`,
		func(r *sql.Rows) error {
			var a Acte
			err := r.Scan(&a.ID, &a.Code, &a.Nom, &a.Prix, &a.Actif)
			t.Actes = append(t.Actes, a)
			return err
		})
	if err != nil {
		return t, err
	}
	err = lister(db, `SELECT id, nom, chambre, service_id, prix_jour, actif FROM lits
		ORDER BY actif DESC, chambre COLLATE NOCASE, nom COLLATE NOCASE`,
		func(r *sql.Rows) error {
			var l Lit
			err := r.Scan(&l.ID, &l.Nom, &l.Chambre, &l.ServiceID, &l.PrixJour, &l.Actif)
			t.Lits = append(t.Lits, l)
			return err
		})
	return t, err
}

// EnregistrerService crée le service (ID 0) ou le modifie. Il renvoie son ID.
func EnregistrerService(db *sql.DB, s Service) (int64, error) {
	nom, err := texte("Le nom du service", s.Nom, 1, 80)
	if err != nil {
		return 0, err
	}
	return enregistrer(db, "services", nom, s.ID,
		`INSERT INTO services (nom, actif, cree_le) VALUES (?, ?, ?)`, []any{nom, s.Actif},
		`UPDATE services SET nom = ?, actif = ? WHERE id = ?`, []any{nom, s.Actif},
		"Un service porte déjà ce nom.")
}

// EnregistrerSalle crée la salle (ID 0) ou la modifie.
func EnregistrerSalle(db *sql.DB, s Salle) (int64, error) {
	nom, err := texte("Le nom de la salle", s.Nom, 1, 80)
	if err != nil {
		return 0, err
	}
	if err := verifierService(db, s.ServiceID); err != nil {
		return 0, err
	}
	return enregistrer(db, "salles", nom, s.ID,
		`INSERT INTO salles (nom, service_id, actif, cree_le) VALUES (?, ?, ?, ?)`, []any{nom, s.ServiceID, s.Actif},
		`UPDATE salles SET nom = ?, service_id = ?, actif = ? WHERE id = ?`, []any{nom, s.ServiceID, s.Actif},
		"Une salle porte déjà ce nom.")
}

// EnregistrerTypeConsultation crée le type de consultation (ID 0) ou le
// modifie. Un changement de prix ne touche pas les factures déjà faites.
func EnregistrerTypeConsultation(db *sql.DB, c TypeConsultation) (int64, error) {
	nom, err := texte("Le nom du type de consultation", c.Nom, 1, 80)
	if err != nil {
		return 0, err
	}
	if c.Prix < 0 || c.Prix > PrixMax {
		return 0, ErreurSaisie("Le prix doit être un nombre positif.")
	}
	if err := verifierService(db, c.ServiceID); err != nil {
		return 0, err
	}
	return enregistrer(db, "types_consultation", nom, c.ID,
		`INSERT INTO types_consultation (nom, service_id, prix, actif, cree_le) VALUES (?, ?, ?, ?, ?)`,
		[]any{nom, c.ServiceID, c.Prix, c.Actif},
		`UPDATE types_consultation SET nom = ?, service_id = ?, prix = ?, actif = ? WHERE id = ?`,
		[]any{nom, c.ServiceID, c.Prix, c.Actif},
		"Un type de consultation porte déjà ce nom.")
}

// EnregistrerOrganisme crée l'organisme (ID 0) ou le modifie.
func EnregistrerOrganisme(db *sql.DB, o Organisme) (int64, error) {
	nom, err := texte("Le nom de l'organisme", o.Nom, 1, 100)
	if err != nil {
		return 0, err
	}
	typeValide := false
	for _, t := range TypesOrganisme {
		typeValide = typeValide || t == o.Type
	}
	if !typeValide {
		return 0, ErreurSaisie("Choisissez le type d'organisme : entreprise, mutuelle ou autre.")
	}
	if o.TauxPriseEnCharge < 0 || o.TauxPriseEnCharge > 100 {
		return 0, ErreurSaisie("La part prise en charge doit être comprise entre 0 et 100 %.")
	}
	tel, err := texte("Le téléphone", o.Telephone, 0, 40)
	if err != nil {
		return 0, err
	}
	adr, err := texte("L'adresse", o.Adresse, 0, 200)
	if err != nil {
		return 0, err
	}
	valeurs := []any{nom, o.Type, tel, adr, o.TauxPriseEnCharge, o.Actif}
	return enregistrer(db, "organismes", nom, o.ID,
		`INSERT INTO organismes (nom, type, telephone, adresse, taux_prise_en_charge, actif, cree_le)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, valeurs,
		`UPDATE organismes SET nom = ?, type = ?, telephone = ?, adresse = ?, taux_prise_en_charge = ?, actif = ?
			WHERE id = ?`, valeurs,
		"Un organisme porte déjà ce nom.")
}

// EnregistrerActe crée l'acte (ID 0) ou le modifie. Un changement de prix
// ne touche pas les factures déjà faites.
func EnregistrerActe(db *sql.DB, a Acte) (int64, error) {
	nom, err := texte("Le nom de l'acte", a.Nom, 1, 100)
	if err != nil {
		return 0, err
	}
	code, err := texte("Le code", strings.ToUpper(a.Code), 0, 20)
	if err != nil {
		return 0, err
	}
	if a.Prix < 0 || a.Prix > PrixMax {
		return 0, ErreurSaisie("Le prix doit être un nombre positif.")
	}
	return enregistrer(db, "actes", nom, a.ID,
		`INSERT INTO actes (code, nom, prix, actif, cree_le) VALUES (?, ?, ?, ?, ?)`, []any{code, nom, a.Prix, a.Actif},
		`UPDATE actes SET code = ?, nom = ?, prix = ?, actif = ? WHERE id = ?`, []any{code, nom, a.Prix, a.Actif},
		"Un acte porte déjà ce nom.")
}

// ---------- Outils ----------

// EnregistrerLit crée le lit (ID 0) ou le modifie. Un lit occupé ne peut
// être ni désactivé ni changé de service : il faut d'abord transférer ou
// faire sortir le patient.
func EnregistrerLit(db *sql.DB, l Lit) (int64, error) {
	nom, err := texte("Le nom du lit", l.Nom, 1, 40)
	if err != nil {
		return 0, err
	}
	chambre, err := texte("La chambre", l.Chambre, 0, 60)
	if err != nil {
		return 0, err
	}
	if l.ServiceID == nil {
		return 0, ErreurSaisie("Choisissez le service du lit.")
	}
	if err := verifierService(db, l.ServiceID); err != nil {
		return 0, err
	}
	if l.PrixJour < 0 || l.PrixJour > PrixMax {
		return 0, ErreurSaisie("Le prix doit être un nombre positif.")
	}
	if l.ID != 0 {
		var service int64
		var statut string
		err := db.QueryRow(`SELECT service_id, statut FROM lits WHERE id = ?`, l.ID).Scan(&service, &statut)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, ErrIntrouvable
		}
		if err != nil {
			return 0, err
		}
		if statut == "occupe" && (!l.Actif || service != *l.ServiceID) {
			return 0, ErreurSaisie("Ce lit est occupé : transférez ou faites sortir le patient avant de le désactiver ou de changer son service.")
		}
	}
	return enregistrer(db, "lits", nom, l.ID,
		`INSERT INTO lits (nom, chambre, service_id, prix_jour, actif, statut_le, cree_le) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		[]any{nom, chambre, l.ServiceID, l.PrixJour, l.Actif, maintenant()},
		`UPDATE lits SET nom = ?, chambre = ?, service_id = ?, prix_jour = ?, actif = ? WHERE id = ?`,
		[]any{nom, chambre, l.ServiceID, l.PrixJour, l.Actif},
		"Un lit porte déjà ce nom.")
}

// nomPris indique si une autre ligne de la table porte déjà ce nom, sans
// tenir compte des majuscules ni des accents (« Medecine » = « Médecine »).
// table est toujours une constante du code, jamais une saisie.
func nomPris(db *sql.DB, table, nom string, id int64) (bool, error) {
	rows, err := db.Query(`SELECT id, nom FROM ` + table)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	cle := Cle(nom)
	for rows.Next() {
		var (
			autreID  int64
			autreNom string
		)
		if err := rows.Scan(&autreID, &autreNom); err != nil {
			return false, err
		}
		if autreID != id && Cle(autreNom) == cle {
			return true, nil
		}
	}
	return false, rows.Err()
}

var sansAccents = strings.NewReplacer(
	"à", "a", "â", "a", "ä", "a", "á", "a", "ç", "c",
	"é", "e", "è", "e", "ê", "e", "ë", "e",
	"î", "i", "ï", "i", "í", "i", "ô", "o", "ö", "o", "ó", "o",
	"ù", "u", "û", "u", "ü", "u", "ú", "u", "ÿ", "y", "œ", "oe", "æ", "ae",
)

// Cle ramène un nom à une forme de comparaison : minuscules, sans accents.
func Cle(nom string) string {
	return sansAccents.Replace(strings.ToLower(strings.Join(strings.Fields(nom), " ")))
}

// ErrIntrouvable signale une ligne qui n'existe pas.
var ErrIntrouvable = errors.New("élément introuvable")

// enregistrer exécute l'insertion (id == 0, valeurs + date du jour) ou la
// mise à jour (valeurs + id).
func enregistrer(db *sql.DB, table, nom string, id int64, insert string, valeurs []any, update string, valeursMaj []any, doublon string) (int64, error) {
	existe, err := nomPris(db, table, nom, id)
	if err != nil {
		return 0, err
	}
	if existe {
		return 0, ErreurSaisie(doublon)
	}
	if id == 0 {
		res, err := db.Exec(insert, append(valeurs, maintenant())...)
		if err != nil {
			return 0, traduire(err, doublon)
		}
		return res.LastInsertId()
	}
	res, err := db.Exec(update, append(valeursMaj, id)...)
	if err != nil {
		return 0, traduire(err, doublon)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return 0, ErrIntrouvable
	}
	return id, nil
}

func traduire(err error, doublon string) error {
	if strings.Contains(err.Error(), "UNIQUE constraint failed") {
		return ErreurSaisie(doublon)
	}
	return err
}

func verifierService(db *sql.DB, id *int64) error {
	if id == nil {
		return nil
	}
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM services WHERE id = ?`, *id).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return ErreurSaisie("Ce service n'existe pas.")
	}
	return nil
}

func lister(db *sql.DB, requete string, lire func(*sql.Rows) error) error {
	rows, err := db.Query(requete)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := lire(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// texte nettoie un champ texte et vérifie sa longueur.
func texte(champ, valeur string, min, max int) (string, error) {
	v := strings.Join(strings.Fields(valeur), " ")
	n := utf8.RuneCountInString(v)
	if n < min {
		return "", ErreurSaisie(champ + " est obligatoire.")
	}
	if n > max {
		return "", ErreurSaisie(champ + " est trop long.")
	}
	return v, nil
}

func maintenant() string { return time.Now().UTC().Format(time.RFC3339) }
