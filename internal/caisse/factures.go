package caisse

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/christiankass/kassmedical-plus/internal/parametres"
	"github.com/christiankass/kassmedical-plus/internal/patients"
)

// MaxLignes est le nombre maximal de lignes d'une facture.
const MaxLignes = 100

// Facture est une facture (ou une pro forma) avec ses lignes et ses
// encaissements.
type Facture struct {
	ID              int64      `json:"id"`
	Numero          string     `json:"numero"`
	ProForma        bool       `json:"proForma"`
	Patient         *Patient   `json:"patient"` // vide : client sans dossier
	Client          string     `json:"client"`
	OrganismeID     *int64     `json:"organismeId"`
	Organisme       string     `json:"organisme"`
	Matricule       string     `json:"matricule"`
	Taux            int        `json:"taux"`
	Total           int64      `json:"total"`
	Remise          int64      `json:"remise"`
	MotifRemise     string     `json:"motifRemise"`
	PartOrganisme   int64      `json:"partOrganisme"`
	PartPatient     int64      `json:"partPatient"`
	Paye            int64      `json:"paye"`
	Reste           int64      `json:"reste"`
	Statut          string     `json:"statut"` // pro_forma, a_payer, partielle, payee, annulee
	Echeance        string     `json:"echeance"`
	CreeLe          string     `json:"creeLe"`
	CreePar         string     `json:"creePar"`
	AnnuleeLe       *string    `json:"annuleeLe"`
	AnnuleePar      string     `json:"annuleePar"`
	MotifAnnulation string     `json:"motifAnnulation"`
	Lignes          []Ligne    `json:"lignes"`
	Paiements       []Paiement `json:"paiements"`
}

// Ajout est une ligne ajoutée à la main depuis un catalogue : un acte,
// un examen ou un type de consultation.
type Ajout struct {
	Type     string `json:"type"` // acte, examen, consultation
	ID       int64  `json:"id"`
	Quantite int64  `json:"quantite"`
}

// NouvelleFacture est une facture à créer.
type NouvelleFacture struct {
	PatientID     *int64  `json:"patientId"`
	Client        string  `json:"client"` // sans dossier
	Elements      []Cle   `json:"elements"`
	Ajouts        []Ajout `json:"ajouts"`
	Remise        int64   `json:"remise"`
	MotifRemise   string  `json:"motifRemise"`
	SansOrganisme bool    `json:"sansOrganisme"` // le patient paie tout lui-même
	ProForma      bool    `json:"proForma"`
}

// Auteur est la personne qui agit à la caisse.
type Auteur struct {
	ID        int64
	Nom       string
	Directeur bool // peut accorder une remise au-delà du maximum
}

// Creer crée une facture : les lignes viennent de ce que le patient doit
// (au prix figé par chaque service) et des ajouts (au prix du
// catalogue). Le serveur recalcule tout : rien n'est pris du navigateur
// sauf le choix des lignes, la remise et son motif.
func Creer(db *sql.DB, n NouvelleFacture, a Auteur) (*Facture, error) {
	n.Client = strings.Join(strings.Fields(n.Client), " ")
	n.MotifRemise = strings.Join(strings.Fields(n.MotifRemise), " ")
	if utf8.RuneCountInString(n.Client) > 120 {
		return nil, ErreurSaisie("Le nom du client est trop long.")
	}
	if utf8.RuneCountInString(n.MotifRemise) > 200 {
		return nil, ErreurSaisie("Le motif de la remise est trop long.")
	}
	if len(n.Elements) == 0 && len(n.Ajouts) == 0 {
		return nil, ErreurSaisie("Choisissez au moins une ligne à facturer.")
	}
	if n.ProForma && len(n.Elements) > 0 {
		return nil, ErreurSaisie("Une pro forma ne contient que des lignes ajoutées depuis le catalogue.")
	}
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var lignes []Ligne
	var ventes []int64
	vus := map[Cle]bool{}
	for _, c := range n.Elements {
		if vus[c] {
			continue
		}
		vus[c] = true
		l, err := chargerElements(tx, filtre{cle: &c})
		if err != nil {
			return nil, err
		}
		if len(l) == 0 {
			return nil, ErreurSaisie("Une des lignes vient d'être facturée par un collègue, ou n'existe plus. Rechargez la page.")
		}
		e := l[0]
		switch {
		case e.PatientID == nil && n.PatientID != nil:
			// Vente sans dossier ajoutée à la facture d'un patient : elle
			// devient la sienne.
		case e.PatientID != nil && n.PatientID == nil:
			n.PatientID = e.PatientID
		case e.PatientID != nil && *e.PatientID != *n.PatientID:
			return nil, ErreurSaisie("Une des lignes appartient à un autre patient.")
		}
		if e.Source == "vente" {
			ventes = append(ventes, e.SourceID)
			if n.Client == "" {
				n.Client = e.Client
			}
		}
		lignes = append(lignes, e.Lignes...)
	}
	for _, aj := range n.Ajouts {
		l, err := ligneAjout(tx, aj)
		if err != nil {
			return nil, err
		}
		lignes = append(lignes, l)
	}
	if len(lignes) > MaxLignes {
		return nil, ErreurSaisie(fmt.Sprintf("%d lignes au maximum par facture.", MaxLignes))
	}

	var p *Patient
	if n.PatientID != nil {
		if p, err = LirePatient(tx, *n.PatientID); errors.Is(err, ErrIntrouvable) {
			return nil, ErreurSaisie("Patient inconnu.")
		} else if err != nil {
			return nil, err
		}
		n.Client = ""
	} else if n.Client == "" && len(ventes) == 0 {
		return nil, ErreurSaisie("Choisissez un patient, ou écrivez le nom du client.")
	}

	var total int64
	for _, l := range lignes {
		total += l.Montant
	}
	if n.Remise < 0 || n.Remise > total {
		return nil, ErreurSaisie("La remise doit être comprise entre zéro et le total de la facture.")
	}
	if n.Remise > 0 {
		if n.MotifRemise == "" {
			return nil, ErreurSaisie("Écrivez le motif de la remise.")
		}
		var max int64
		if err := tx.QueryRow(`SELECT remise_max FROM clinique LIMIT 1`).Scan(&max); err != nil {
			return nil, err
		}
		if !a.Directeur && n.Remise*100 > total*max {
			return nil, ErreurSaisie(fmt.Sprintf("Vous pouvez accorder %d %% de remise au plus. Au-delà, demandez au directeur.", max))
		}
	}
	net := total - n.Remise
	var organismeID *int64
	var taux int
	var matricule string
	if p != nil && p.OrganismeID != nil && !n.SansOrganisme {
		organismeID, taux, matricule = p.OrganismeID, p.Taux, p.Matricule
	}
	partOrganisme := (net*int64(taux) + 50) / 100
	partPatient := net - partOrganisme

	statut, prefixe := "a_payer", "F"
	if n.ProForma {
		statut, prefixe = "pro_forma", "P"
	} else if partPatient == 0 {
		statut = "payee" // tout est payé par l'organisme
	}
	numero, err := nouveauNumero(tx, "factures", prefixe)
	if err != nil {
		return nil, err
	}
	res, err := tx.Exec(`INSERT INTO factures (numero, patient_id, client, organisme_id, matricule, taux, total, remise,
		motif_remise, part_organisme, part_patient, statut, cree_le, cree_par) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		numero, n.PatientID, n.Client, organismeID, matricule, taux, total, n.Remise, n.MotifRemise, partOrganisme,
		partPatient, statut, horodatage(), a.Nom)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	for i, l := range lignes {
		if _, err := tx.Exec(`INSERT INTO lignes_facture (facture_id, source, source_id, code, libelle, quantite, prix_unitaire, ordre)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, id, l.Source, l.SourceID, l.Code, l.Libelle, l.Quantite, l.PrixUnitaire, i+1); err != nil {
			return nil, err
		}
	}
	if statut == "payee" {
		if err := marquerVentes(tx, id, "payee"); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return Lire(db, id)
}

// ligneAjout renvoie la ligne d'un acte, d'un examen ou d'un type de
// consultation du catalogue, à son prix actuel.
func ligneAjout(q requeteur, a Ajout) (Ligne, error) {
	if a.Quantite <= 0 || a.Quantite > 1000 {
		return Ligne{}, ErreurSaisie("Chaque quantité doit être comprise entre 1 et 1000.")
	}
	l := Ligne{Source: "acte", Quantite: a.Quantite}
	var err error
	switch a.Type {
	case "acte":
		err = q.QueryRow(`SELECT code, nom, prix FROM actes WHERE id = ? AND actif = 1`, a.ID).Scan(&l.Code, &l.Libelle, &l.PrixUnitaire)
	case "examen":
		err = q.QueryRow(`SELECT code, libelle, prix FROM examens WHERE id = ? AND actif = 1`, a.ID).Scan(&l.Code, &l.Libelle, &l.PrixUnitaire)
	case "consultation":
		err = q.QueryRow(`SELECT nom, prix FROM types_consultation WHERE id = ? AND actif = 1`, a.ID).Scan(&l.Libelle, &l.PrixUnitaire)
	default:
		return l, ErreurSaisie("Ligne inconnue.")
	}
	if errors.Is(err, sql.ErrNoRows) {
		return l, ErreurSaisie("Une des lignes ajoutées n'est plus au catalogue.")
	}
	l.Montant = l.Quantite * l.PrixUnitaire
	return l, err
}

// nouveauNumero donne le numéro suivant de l'année dans une table :
// F26-0001 pour une facture, P26-0001 pour une pro forma, R26-0001 pour
// un reçu.
func nouveauNumero(tx *sql.Tx, table, lettre string) (string, error) {
	prefixe := lettre + maintenant().Format("06") + "-"
	var n sql.NullInt64
	err := tx.QueryRow(`SELECT max(CAST(substr(numero, ?) AS INTEGER)) FROM `+table+` WHERE substr(numero, 1, ?) = ?`,
		len(prefixe)+1, len(prefixe), prefixe).Scan(&n)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s%04d", prefixe, n.Int64+1), nil
}

// marquerVentes donne aux ventes au comptoir d'une facture le statut
// payee ou a_encaisser, pour que la pharmacie le voie.
func marquerVentes(tx *sql.Tx, factureID int64, statut string) error {
	_, err := tx.Exec(`UPDATE ventes SET statut = ? WHERE statut != 'annulee' AND id IN
		(SELECT source_id FROM lignes_facture WHERE facture_id = ? AND source = 'vente')`, statut, factureID)
	return err
}

const colonnesFacture = `id, numero, patient_id, client, organisme_id, matricule, taux, total, remise, motif_remise,
	part_organisme, part_patient, paye, statut, echeance, cree_le, cree_par, annulee_le, annulee_par, motif_annulation,
	coalesce((SELECT nom FROM organismes WHERE id = organisme_id), '')`

func scannerFacture(s interface{ Scan(...any) error }) (*Facture, *int64, error) {
	var f Facture
	var patientID *int64
	err := s.Scan(&f.ID, &f.Numero, &patientID, &f.Client, &f.OrganismeID, &f.Matricule, &f.Taux, &f.Total, &f.Remise,
		&f.MotifRemise, &f.PartOrganisme, &f.PartPatient, &f.Paye, &f.Statut, &f.Echeance, &f.CreeLe, &f.CreePar,
		&f.AnnuleeLe, &f.AnnuleePar, &f.MotifAnnulation, &f.Organisme)
	if err != nil {
		return nil, nil, err
	}
	f.ProForma = f.Statut == "pro_forma"
	if f.Statut == "a_payer" || f.Statut == "partielle" {
		f.Reste = f.PartPatient - f.Paye
	}
	return &f, patientID, nil
}

// Lire renvoie une facture avec ses lignes et ses encaissements.
func Lire(db *sql.DB, id int64) (*Facture, error) {
	f, patientID, err := scannerFacture(db.QueryRow(`SELECT `+colonnesFacture+` FROM factures WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrIntrouvable
	}
	if err != nil {
		return nil, err
	}
	if patientID != nil {
		if f.Patient, err = LirePatient(db, *patientID); err != nil {
			return nil, err
		}
	}
	rows, err := db.Query(`SELECT source, source_id, code, libelle, quantite, prix_unitaire
		FROM lignes_facture WHERE facture_id = ? ORDER BY ordre`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	f.Lignes = []Ligne{}
	for rows.Next() {
		var l Ligne
		if err := rows.Scan(&l.Source, &l.SourceID, &l.Code, &l.Libelle, &l.Quantite, &l.PrixUnitaire); err != nil {
			return nil, err
		}
		l.Montant = l.Quantite * l.PrixUnitaire
		f.Lignes = append(f.Lignes, l)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	f.Paiements, err = paiements(db, `facture_id = ?`, id)
	return f, err
}

// Resume est une ligne de la liste des factures.
type Resume struct {
	ID            int64  `json:"id"`
	Numero        string `json:"numero"`
	Statut        string `json:"statut"`
	Patient       string `json:"patient"` // nom, ou client sans dossier
	NumeroPatient string `json:"numeroPatient"`
	PatientID     *int64 `json:"patientId"`
	Organisme     string `json:"organisme"`
	Total         int64  `json:"total"` // après remise
	PartPatient   int64  `json:"partPatient"`
	Paye          int64  `json:"paye"`
	Reste         int64  `json:"reste"`
	Echeance      string `json:"echeance"`
	CreeLe        string `json:"creeLe"`
	CreePar       string `json:"creePar"`
}

// Filtre choisit les factures listées.
type Filtre struct {
	Q         string // numéro, nom ou numéro du patient
	Jour      string // AAAA-MM-JJ ; vide : toutes les dates
	Etat      string // dues, payees, annulees, pro_forma ; vide : toutes
	PatientID *int64
}

// MaxFactures limite la liste des factures.
const MaxFactures = 200

// Factures renvoie les factures choisies, la plus récente d'abord. Les
// factures dues sont rangées par échéance.
func Factures(db *sql.DB, f Filtre) ([]Resume, error) {
	requete := `SELECT f.id, f.numero, f.statut, f.client, f.patient_id, coalesce(p.numero, ''), coalesce(p.nom, ''),
		coalesce(p.post_nom, ''), coalesce(p.prenom, ''), coalesce(o.nom, ''), f.total - f.remise, f.part_patient,
		f.paye, f.echeance, f.cree_le, f.cree_par
		FROM factures f LEFT JOIN patients p ON p.id = f.patient_id LEFT JOIN organismes o ON o.id = f.organisme_id
		WHERE 1 = 1`
	var args []any
	ordre := ` ORDER BY f.id DESC`
	switch f.Etat {
	case "":
	case "dues":
		requete += ` AND f.statut IN ('a_payer', 'partielle')`
		ordre = ` ORDER BY f.echeance = '', f.echeance, f.id`
	case "payees":
		requete += ` AND f.statut = 'payee'`
	case "annulees":
		requete += ` AND f.statut = 'annulee'`
	case "pro_forma":
		requete += ` AND f.statut = 'pro_forma'`
	default:
		return nil, ErreurSaisie("Filtre inconnu.")
	}
	if f.Jour != "" {
		debut, err := debutDuJour(f.Jour)
		if err != nil {
			return nil, err
		}
		fin, _ := debutDuJour(jourSuivant(f.Jour))
		requete += ` AND f.cree_le >= ? AND f.cree_le < ?`
		args = append(args, debut, fin)
	}
	if f.PatientID != nil {
		requete += ` AND f.patient_id = ?`
		args = append(args, *f.PatientID)
	}
	for _, mot := range strings.Fields(parametres.Cle(f.Q)) {
		requete += ` AND (lower(f.numero) LIKE ? ESCAPE '\' OR p.recherche LIKE ? ESCAPE '\' OR lower(f.client) LIKE ? ESCAPE '\')`
		m := "%" + echapper(mot) + "%"
		args = append(args, m, m, m)
	}
	requete += ordre + ` LIMIT ?`
	args = append(args, MaxFactures)
	rows, err := db.Query(requete, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	res := []Resume{}
	for rows.Next() {
		var (
			r      Resume
			client string
			i      patients.Identite
		)
		if err := rows.Scan(&r.ID, &r.Numero, &r.Statut, &client, &r.PatientID, &r.NumeroPatient, &i.Nom, &i.PostNom,
			&i.Prenom, &r.Organisme, &r.Total, &r.PartPatient, &r.Paye, &r.Echeance, &r.CreeLe, &r.CreePar); err != nil {
			return nil, err
		}
		r.Patient = client
		if r.PatientID != nil {
			r.Patient = i.NomComplet()
		}
		if r.Statut == "a_payer" || r.Statut == "partielle" {
			r.Reste = r.PartPatient - r.Paye
		}
		res = append(res, r)
	}
	return res, rows.Err()
}

// jourSuivant renvoie le lendemain d'un jour AAAA-MM-JJ valide.
func jourSuivant(jour string) string {
	j, _ := time.ParseInLocation(time.DateOnly, jour, maintenant().Location())
	return j.AddDate(0, 0, 1).Format(time.DateOnly)
}

func echapper(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// Annuler annule une facture avec un motif. Ce que le patient avait payé
// lui est rendu en espèces, par un remboursement inscrit dans la caisse
// de celui qui annule. Ses lignes redeviennent à facturer.
func Annuler(db *sql.DB, id int64, motif string, a Auteur) (*Facture, error) {
	motif = strings.Join(strings.Fields(motif), " ")
	if utf8.RuneCountInString(motif) < 3 {
		return nil, ErreurSaisie("Écrivez le motif de l'annulation.")
	}
	if utf8.RuneCountInString(motif) > 200 {
		return nil, ErreurSaisie("Le motif est trop long.")
	}
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var statut string
	var paye int64
	err = tx.QueryRow(`SELECT statut, paye FROM factures WHERE id = ?`, id).Scan(&statut, &paye)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrIntrouvable
	}
	if err != nil {
		return nil, err
	}
	if statut == "annulee" {
		return nil, ErreurSaisie("Cette facture est déjà annulée.")
	}
	if attente, err := enAttenteMobile(tx, id); err != nil {
		return nil, err
	} else if attente {
		return nil, errMobileEnCours
	}
	le := horodatage()
	if paye > 0 {
		numero, err := nouveauNumero(tx, "paiements", "R")
		if err != nil {
			return nil, err
		}
		var monnaie string
		if err := tx.QueryRow(`SELECT monnaie FROM clinique LIMIT 1`).Scan(&monnaie); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(`INSERT INTO paiements (facture_id, numero, montant, mode, monnaie, recu, motif, le, caissier_id, par)
			VALUES (?, ?, ?, 'especes', ?, ?, ?, ?, ?, ?)`, id, numero, -paye, monnaie, -paye*100, "Remboursement : "+motif,
			le, a.ID, a.Nom); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(`UPDATE factures SET statut = 'annulee', annulee_le = ?, annulee_par = ?, motif_annulation = ?
		WHERE id = ?`, le, a.Nom, motif, id); err != nil {
		return nil, err
	}
	if statut != "pro_forma" {
		if err := marquerVentes(tx, id, "a_encaisser"); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return Lire(db, id)
}

// Tarif est une ligne du catalogue que la caisse peut ajouter.
type Tarif struct {
	Type    string `json:"type"` // acte, examen, consultation
	ID      int64  `json:"id"`
	Code    string `json:"code"`
	Libelle string `json:"libelle"`
	Famille string `json:"famille"`
	Prix    int64  `json:"prix"`
}

// Tarifs renvoie les actes, examens et types de consultation actifs dont
// le code ou le nom contient tous les mots de q.
func Tarifs(db *sql.DB, q string) ([]Tarif, error) {
	rows, err := db.Query(`SELECT 'acte', id, code, nom, 'Actes', prix FROM actes WHERE actif = 1
		UNION ALL SELECT 'consultation', id, '', nom, 'Consultations', prix FROM types_consultation WHERE actif = 1
		UNION ALL SELECT 'examen', id, code, libelle, CASE type WHEN 'labo' THEN 'Laboratoire' ELSE 'Imagerie' END, prix
			FROM examens WHERE actif = 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	mots := strings.Fields(parametres.Cle(q))
	res := []Tarif{}
	for rows.Next() {
		var t Tarif
		if err := rows.Scan(&t.Type, &t.ID, &t.Code, &t.Libelle, &t.Famille, &t.Prix); err != nil {
			return nil, err
		}
		cle := parametres.Cle(t.Code + " " + t.Libelle)
		ok := true
		for _, m := range mots {
			ok = ok && strings.Contains(cle, m)
		}
		if ok {
			res = append(res, t)
		}
		if len(res) == 30 {
			break
		}
	}
	return res, rows.Err()
}
