package caisse

import (
	"database/sql"
	"errors"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/christiankass/kassmedical-plus/internal/patients"
)

// Paiement est un encaissement sur une facture, ou un remboursement
// (montant négatif) quand une facture payée est annulée.
type Paiement struct {
	ID        int64   `json:"id"`
	FactureID int64   `json:"factureId"`
	Numero    string  `json:"numero"` // numéro du reçu
	Montant   int64   `json:"montant"`
	Mode      string  `json:"mode"` // especes, carte, mobile
	Monnaie   string  `json:"monnaie"`
	Recu      float64 `json:"recu"` // donné par le patient, dans sa monnaie
	Taux      float64 `json:"taux"`
	Rendu     int64   `json:"rendu"`
	Motif     string  `json:"motif"`
	Le        string  `json:"le"`
	Par       string  `json:"par"`
	Cloture   bool    `json:"cloture"`
}

func paiements(q requeteur, condition string, args ...any) ([]Paiement, error) {
	rows, err := q.Query(`SELECT id, facture_id, numero, montant, mode, monnaie, recu, taux, rendu, motif, le, par,
		cloture_id IS NOT NULL FROM paiements WHERE `+condition+` ORDER BY id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	res := []Paiement{}
	for rows.Next() {
		var p Paiement
		var recu int64
		if err := rows.Scan(&p.ID, &p.FactureID, &p.Numero, &p.Montant, &p.Mode, &p.Monnaie, &recu, &p.Taux, &p.Rendu,
			&p.Motif, &p.Le, &p.Par, &p.Cloture); err != nil {
			return nil, err
		}
		p.Recu = float64(recu) / 100
		res = append(res, p)
	}
	return res, rows.Err()
}

// NouveauPaiement est un encaissement à enregistrer.
type NouveauPaiement struct {
	Mode     string  `json:"mode"`     // especes, carte
	Monnaie  string  `json:"monnaie"`  // vide : monnaie principale
	Recu     float64 `json:"recu"`     // ce que le patient donne
	Echeance string  `json:"echeance"` // date prévue pour le reste, s'il en reste
}

// MontantMax protège des fautes de frappe énormes.
const MontantMax = 1_000_000_000

// Encaisser enregistre ce que le patient donne. Au-delà du reste à
// payer, la différence est la monnaie à rendre (en monnaie principale).
// En deçà, c'est un acompte : la facture reste due.
func Encaisser(db *sql.DB, factureID int64, n NouveauPaiement, a Auteur) (*Facture, *Paiement, error) {
	if n.Mode != "especes" && n.Mode != "carte" {
		return nil, nil, ErreurSaisie("Choisissez le mode de paiement : espèces ou carte.")
	}
	if !(n.Recu > 0) || n.Recu > MontantMax {
		return nil, nil, ErreurSaisie("Écrivez le montant reçu.")
	}
	tx, err := db.Begin()
	if err != nil {
		return nil, nil, err
	}
	defer tx.Rollback()
	var (
		statut, echeance  string
		partPatient, paye int64
	)
	err = tx.QueryRow(`SELECT statut, part_patient, paye, echeance FROM factures WHERE id = ?`, factureID).
		Scan(&statut, &partPatient, &paye, &echeance)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, ErrIntrouvable
	}
	if err != nil {
		return nil, nil, err
	}
	switch statut {
	case "pro_forma":
		return nil, nil, ErreurSaisie("Une pro forma est un devis : elle ne s'encaisse pas.")
	case "payee":
		return nil, nil, ErreurSaisie("Cette facture est déjà payée.")
	case "annulee":
		return nil, nil, ErreurSaisie("Cette facture est annulée.")
	}
	reste := partPatient - paye
	if attente, err := enAttenteMobile(tx, factureID); err != nil {
		return nil, nil, err
	} else if attente {
		return nil, nil, errMobileEnCours
	}

	var principale, secondaire string
	if err := tx.QueryRow(`SELECT monnaie, monnaie_secondaire FROM clinique LIMIT 1`).Scan(&principale, &secondaire); err != nil {
		return nil, nil, err
	}
	if n.Monnaie == "" {
		n.Monnaie = principale
	}
	recu := int64(math.Round(n.Recu * 100))
	taux := 1.0
	var valeur int64
	switch {
	case n.Monnaie == principale:
		if recu%100 != 0 {
			return nil, nil, ErreurSaisie("Le montant en " + principale + " s'écrit sans centimes.")
		}
		valeur = recu / 100
	case secondaire != "" && n.Monnaie == secondaire:
		if n.Mode == "carte" {
			return nil, nil, ErreurSaisie("Le paiement par carte se fait en " + principale + ".")
		}
		t, err := TauxDuJour(tx)
		if err != nil {
			return nil, nil, err
		}
		if t == nil {
			return nil, nil, ErreurSaisie("Saisissez d'abord le taux de change du jour.")
		}
		taux = t.Taux
		valeur = int64(math.Round(float64(recu) * taux / 100))
	default:
		return nil, nil, ErreurSaisie("Monnaie non acceptée à la caisse.")
	}
	if n.Mode == "carte" && valeur > reste {
		return nil, nil, ErreurSaisie("Par carte, le montant ne peut pas dépasser le reste à payer.")
	}
	montant := min(valeur, reste)
	if montant <= 0 {
		return nil, nil, ErreurSaisie("Le montant reçu est trop petit.")
	}
	rendu := valeur - montant

	nouveauStatut := "partielle"
	if paye+montant == partPatient {
		nouveauStatut, echeance = "payee", ""
	} else if n.Echeance != "" {
		j, err := time.ParseInLocation(time.DateOnly, n.Echeance, maintenant().Location())
		if err != nil {
			return nil, nil, ErreurSaisie("Date prévue pour le reste invalide.")
		}
		if n.Echeance < aujourdhui() || j.After(maintenant().AddDate(2, 0, 0)) {
			return nil, nil, ErreurSaisie("La date prévue pour le reste doit être à venir.")
		}
		echeance = n.Echeance
	}

	numero, err := nouveauNumero(tx, "paiements", "R")
	if err != nil {
		return nil, nil, err
	}
	res, err := tx.Exec(`INSERT INTO paiements (facture_id, numero, montant, mode, monnaie, recu, taux, rendu, le, caissier_id, par)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, factureID, numero, montant, n.Mode, n.Monnaie, recu, taux, rendu,
		horodatage(), a.ID, a.Nom)
	if err != nil {
		return nil, nil, err
	}
	paiementID, _ := res.LastInsertId()
	if _, err := tx.Exec(`UPDATE factures SET paye = paye + ?, statut = ?, echeance = ? WHERE id = ?`,
		montant, nouveauStatut, echeance, factureID); err != nil {
		return nil, nil, err
	}
	if nouveauStatut == "payee" {
		if err := marquerVentes(tx, factureID, "payee"); err != nil {
			return nil, nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, err
	}
	f, err := Lire(db, factureID)
	if err != nil {
		return nil, nil, err
	}
	for _, p := range f.Paiements {
		if p.ID == paiementID {
			return f, &p, nil
		}
	}
	return f, nil, nil
}

// ---------- Taux de change ----------

// Taux est le taux de change du jour : 1 unité de monnaie secondaire
// vaut Taux unités de monnaie principale.
type Taux struct {
	Jour     string  `json:"jour"`
	Monnaie  string  `json:"monnaie"`
	Taux     float64 `json:"taux"`
	SaisiLe  string  `json:"saisiLe"`
	SaisiPar string  `json:"saisiPar"`
}

// TauxDuJour renvoie le taux du jour, ou nil s'il n'a pas été saisi.
func TauxDuJour(q requeteur) (*Taux, error) {
	var t Taux
	err := q.QueryRow(`SELECT jour, monnaie, taux, saisi_le, saisi_par FROM taux_change WHERE jour = ?`, aujourdhui()).
		Scan(&t.Jour, &t.Monnaie, &t.Taux, &t.SaisiLe, &t.SaisiPar)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &t, err
}

// DefinirTaux enregistre (ou corrige) le taux du jour. Les encaissements
// déjà faits gardent le taux qu'ils ont utilisé.
func DefinirTaux(db *sql.DB, taux float64, par string) (*Taux, error) {
	if !(taux > 0) || taux > 10_000_000 {
		return nil, ErreurSaisie("Écrivez un taux de change positif.")
	}
	var secondaire string
	if err := db.QueryRow(`SELECT monnaie_secondaire FROM clinique LIMIT 1`).Scan(&secondaire); err != nil {
		return nil, err
	}
	if secondaire == "" {
		return nil, ErreurSaisie("Votre clinique n'encaisse qu'une seule monnaie.")
	}
	taux = math.Round(taux*10000) / 10000
	_, err := db.Exec(`INSERT INTO taux_change (jour, monnaie, taux, saisi_le, saisi_par) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (jour) DO UPDATE SET taux = excluded.taux, saisi_le = excluded.saisi_le, saisi_par = excluded.saisi_par`,
		aujourdhui(), secondaire, taux, horodatage(), par)
	if err != nil {
		return nil, err
	}
	return TauxDuJour(db)
}

// ---------- Clôture de caisse ----------

// Totaux résument des encaissements : ce qui doit être dans le tiroir,
// par monnaie, et ce qui est passé par carte ou par Mobile Money.
type Totaux struct {
	Nombre         int    `json:"nombre"`
	Depuis         string `json:"depuis"`
	Especes        int64  `json:"especes"` // monnaie principale, monnaie rendue et remboursements déduits
	Devise         int64  `json:"devise"`  // monnaie secondaire, en centimes
	Carte          int64  `json:"carte"`
	Mobile         int64  `json:"mobile"` // porté sur les factures, en monnaie principale
	Remboursements int64  `json:"remboursements"`
	Total          int64  `json:"total"` // porté sur les factures
}

func (t *Totaux) ajouter(p Paiement, principale string) {
	if t.Nombre == 0 || p.Le < t.Depuis {
		t.Depuis = p.Le
	}
	t.Nombre++
	t.Total += p.Montant
	recu := int64(math.Round(p.Recu * 100))
	switch {
	case p.Mode == "carte":
		t.Carte += p.Montant
	case p.Mode == "mobile":
		t.Mobile += p.Montant
	case p.Monnaie == principale:
		t.Especes += recu/100 - p.Rendu
	default:
		t.Devise += recu
		t.Especes -= p.Rendu
	}
	if p.Montant < 0 {
		t.Remboursements -= p.Montant
	}
}

// Caisse est la caisse ouverte d'un caissier : ses encaissements depuis
// sa dernière clôture.
type Caisse struct {
	Totaux    Totaux     `json:"totaux"`
	Paiements []Paiement `json:"paiements"`
}

// LireCaisse renvoie la caisse ouverte d'un caissier.
func LireCaisse(db *sql.DB, caissierID int64) (*Caisse, error) {
	return lireCaisse(db, caissierID)
}

func lireCaisse(q requeteur, caissierID int64) (*Caisse, error) {
	var principale string
	if err := q.QueryRow(`SELECT monnaie FROM clinique LIMIT 1`).Scan(&principale); err != nil {
		return nil, err
	}
	l, err := paiements(q, `caissier_id = ? AND cloture_id IS NULL`, caissierID)
	if err != nil {
		return nil, err
	}
	c := &Caisse{Paiements: l}
	for _, p := range l {
		c.Totaux.ajouter(p, principale)
	}
	return c, nil
}

// Cloture est l'arrêt de la caisse d'un caissier : ce qui était attendu
// et ce qu'il a compté.
type Cloture struct {
	ID              int64  `json:"id"`
	CaissierID      int64  `json:"caissierId"`
	Caissier        string `json:"caissier"`
	Le              string `json:"le"`
	Totaux          Totaux `json:"totaux"`
	EspecesComptees int64  `json:"especesComptees"`
	DeviseComptee   int64  `json:"deviseComptee"` // centimes
	EcartEspeces    int64  `json:"ecartEspeces"`
	EcartDevise     int64  `json:"ecartDevise"`
	Note            string `json:"note"`
}

// Cloturer arrête la caisse ouverte du caissier avec ce qu'il a compté
// dans son tiroir.
func Cloturer(db *sql.DB, a Auteur, especesComptees int64, deviseComptee float64, note string) (*Cloture, error) {
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > 500 {
		return nil, ErreurSaisie("La note est trop longue.")
	}
	if especesComptees < 0 || especesComptees > MontantMax || deviseComptee < 0 || deviseComptee > MontantMax {
		return nil, ErreurSaisie("Écrivez ce que vous avez compté dans le tiroir.")
	}
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	c, err := lireCaisse(tx, a.ID)
	if err != nil {
		return nil, err
	}
	if c.Totaux.Nombre == 0 {
		return nil, ErreurSaisie("Aucun encaissement à clôturer depuis votre dernière clôture.")
	}
	t := c.Totaux
	devise := int64(math.Round(deviseComptee * 100))
	res, err := tx.Exec(`INSERT INTO clotures (caissier_id, caissier, depuis, le, nombre, especes, devise, carte, mobile, remboursements,
		especes_comptees, devise_comptee, note) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		a.ID, a.Nom, t.Depuis, horodatage(), t.Nombre, t.Especes, t.Devise, t.Carte, t.Mobile, t.Remboursements, especesComptees, devise, note)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	if _, err := tx.Exec(`UPDATE paiements SET cloture_id = ? WHERE caissier_id = ? AND cloture_id IS NULL`, id, a.ID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	l, err := Clotures(db, nil, id)
	if err != nil || len(l) == 0 {
		return nil, err
	}
	return &l[0], nil
}

// Clotures renvoie les dernières clôtures, d'un caissier ou de tous, la
// plus récente d'abord. Avec id, seulement celle-là.
func Clotures(db *sql.DB, caissierID *int64, id int64) ([]Cloture, error) {
	requete := `SELECT id, caissier_id, caissier, depuis, le, nombre, especes, devise, carte, mobile, remboursements,
		especes_comptees, devise_comptee, note FROM clotures WHERE 1 = 1`
	var args []any
	if caissierID != nil {
		requete += ` AND caissier_id = ?`
		args = append(args, *caissierID)
	}
	if id != 0 {
		requete += ` AND id = ?`
		args = append(args, id)
	}
	rows, err := db.Query(requete+` ORDER BY id DESC LIMIT 60`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	res := []Cloture{}
	for rows.Next() {
		var c Cloture
		t := &c.Totaux
		if err := rows.Scan(&c.ID, &c.CaissierID, &c.Caissier, &t.Depuis, &c.Le, &t.Nombre, &t.Especes, &t.Devise, &t.Carte,
			&t.Mobile, &t.Remboursements, &c.EspecesComptees, &c.DeviseComptee, &c.Note); err != nil {
			return nil, err
		}
		c.EcartEspeces = c.EspecesComptees - t.Especes
		c.EcartDevise = c.DeviseComptee - t.Devise
		res = append(res, c)
	}
	return res, rows.Err()
}

// ---------- Relevé des organismes ----------

// LigneReleve est une facture d'un patient conventionné.
type LigneReleve struct {
	FactureID     int64  `json:"factureId"`
	Numero        string `json:"numero"`
	Date          string `json:"date"`
	Patient       string `json:"patient"`
	NumeroPatient string `json:"numeroPatient"`
	Matricule     string `json:"matricule"`
	Montant       int64  `json:"montant"` // après remise
	Taux          int    `json:"taux"`
	PartOrganisme int64  `json:"partOrganisme"`
}

// OrganismeReleve est un organisme et ce qu'il doit pour le mois.
type OrganismeReleve struct {
	ID        int64  `json:"id"`
	Nom       string `json:"nom"`
	Type      string `json:"type"`
	Telephone string `json:"telephone"`
	Adresse   string `json:"adresse"`
	Nombre    int    `json:"nombre"`
	Total     int64  `json:"total"`
}

// Releve est le relevé mensuel d'un organisme : la part qu'il doit pour
// chaque facture de ses membres.
type Releve struct {
	Organisme OrganismeReleve `json:"organisme"`
	Mois      string          `json:"mois"` // AAAA-MM
	Lignes    []LigneReleve   `json:"lignes"`
}

// bornesMois renvoie les horodatages (UTC) du début du mois et du mois
// suivant.
func bornesMois(mois string) (string, string, error) {
	m, err := time.ParseInLocation("2006-01", mois, maintenant().Location())
	if err != nil {
		return "", "", ErreurSaisie("Mois invalide.")
	}
	return m.UTC().Format(time.RFC3339), m.AddDate(0, 1, 0).UTC().Format(time.RFC3339), nil
}

// Organismes renvoie les organismes avec le nombre et la part de leurs
// factures du mois (ceux qui n'ont rien et sont désactivés sont omis).
func Organismes(db *sql.DB, mois string) ([]OrganismeReleve, error) {
	debut, fin, err := bornesMois(mois)
	if err != nil {
		return nil, err
	}
	rows, err := db.Query(`SELECT o.id, o.nom, o.type, o.telephone, o.adresse, count(f.id), coalesce(sum(f.part_organisme), 0)
		FROM organismes o LEFT JOIN factures f ON f.organisme_id = o.id AND f.statut NOT IN ('annulee', 'pro_forma')
			AND f.part_organisme > 0 AND f.cree_le >= ? AND f.cree_le < ?
		GROUP BY o.id HAVING o.actif = 1 OR count(f.id) > 0 ORDER BY o.nom COLLATE NOCASE`, debut, fin)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	res := []OrganismeReleve{}
	for rows.Next() {
		var o OrganismeReleve
		if err := rows.Scan(&o.ID, &o.Nom, &o.Type, &o.Telephone, &o.Adresse, &o.Nombre, &o.Total); err != nil {
			return nil, err
		}
		res = append(res, o)
	}
	return res, rows.Err()
}

// LireReleve renvoie le relevé d'un organisme pour un mois.
func LireReleve(db *sql.DB, organismeID int64, mois string) (*Releve, error) {
	l, err := Organismes(db, mois)
	if err != nil {
		return nil, err
	}
	r := &Releve{Mois: mois, Lignes: []LigneReleve{}}
	trouve := false
	for _, o := range l {
		if o.ID == organismeID {
			r.Organisme, trouve = o, true
		}
	}
	if !trouve {
		return nil, ErrIntrouvable
	}
	debut, fin, _ := bornesMois(mois)
	rows, err := db.Query(`SELECT f.id, f.numero, f.cree_le, p.numero, p.nom, p.post_nom, p.prenom, f.matricule,
		f.total - f.remise, f.taux, f.part_organisme
		FROM factures f JOIN patients p ON p.id = f.patient_id
		WHERE f.organisme_id = ? AND f.statut NOT IN ('annulee', 'pro_forma') AND f.part_organisme > 0
			AND f.cree_le >= ? AND f.cree_le < ? ORDER BY f.id`, organismeID, debut, fin)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			x LigneReleve
			i patients.Identite
		)
		if err := rows.Scan(&x.FactureID, &x.Numero, &x.Date, &x.NumeroPatient, &i.Nom, &i.PostNom, &i.Prenom, &x.Matricule,
			&x.Montant, &x.Taux, &x.PartOrganisme); err != nil {
			return nil, err
		}
		x.Patient = i.NomComplet()
		r.Lignes = append(r.Lignes, x)
	}
	return r, rows.Err()
}
