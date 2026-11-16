// Package caisse gère la facturation et la caisse : ce qui reste à
// facturer (consultations, examens, médicaments délivrés, ventes au
// comptoir), les factures et pro forma, les encaissements en espèces ou
// par carte, le taux de change du jour, la clôture de caisse et le relevé
// mensuel des organismes conventionnés.
//
// Une facture n'est jamais effacée : on l'annule avec un motif.
package caisse

import (
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/hospitalisation"
	"github.com/christiankass/kassmedical-plus/internal/parametres"
	"github.com/christiankass/kassmedical-plus/internal/patients"
	"github.com/christiankass/kassmedical-plus/internal/pharmacie"
)

// ErreurSaisie est une erreur due à la saisie, montrable telle quelle.
type ErreurSaisie = parametres.ErreurSaisie

// ErrIntrouvable signale une facture (ou un élément) inconnu.
var ErrIntrouvable = errors.New("élément introuvable")

var maintenant = time.Now

func horodatage() string { return maintenant().UTC().Format(time.RFC3339) }

// aujourdhui renvoie la date locale du jour, AAAA-MM-JJ.
func aujourdhui() string { return maintenant().Format(time.DateOnly) }

// debutDuJour renvoie l'horodatage (UTC) du début d'un jour local.
func debutDuJour(jour string) (string, error) {
	j, err := time.ParseInLocation(time.DateOnly, jour, maintenant().Location())
	if err != nil {
		return "", ErreurSaisie("Date invalide.")
	}
	return j.UTC().Format(time.RFC3339), nil
}

// requeteur est une base ou une transaction.
type requeteur interface {
	Query(query string, args ...any) (*sql.Rows, error)
	QueryRow(query string, args ...any) *sql.Row
}

// Patient résume le patient d'une facture : son identité et qui paie,
// jamais rien de médical.
type Patient struct {
	ID          int64  `json:"id"`
	Numero      string `json:"numero"`
	NomComplet  string `json:"nomComplet"`
	Sexe        string `json:"sexe"`
	Age         int    `json:"age"`
	Telephone   string `json:"telephone"`
	OrganismeID *int64 `json:"organismeId"` // prise en charge actuelle ; vide = privé
	Organisme   string `json:"organisme"`
	Taux        int    `json:"taux"` // part de l'organisme (%)
	Matricule   string `json:"matricule"`
}

// LirePatient renvoie le patient avec sa prise en charge actuelle (un
// organisme désactivé ne prend plus rien en charge).
func LirePatient(q requeteur, id int64) (*Patient, error) {
	var (
		p     Patient
		i     patients.Identite
		actif sql.NullBool
	)
	err := q.QueryRow(`SELECT p.id, p.numero, p.nom, p.post_nom, p.prenom, p.sexe, p.date_naissance, p.telephone1,
		pc.organisme_id, coalesce(o.nom, ''), coalesce(o.taux_prise_en_charge, 0), coalesce(pc.matricule, ''), o.actif
		FROM patients p
		LEFT JOIN prises_en_charge pc ON pc.id = (SELECT max(id) FROM prises_en_charge WHERE patient_id = p.id)
		LEFT JOIN organismes o ON o.id = pc.organisme_id
		WHERE p.id = ?`, id).
		Scan(&p.ID, &p.Numero, &i.Nom, &i.PostNom, &i.Prenom, &p.Sexe, &i.DateNaissance, &p.Telephone,
			&p.OrganismeID, &p.Organisme, &p.Taux, &p.Matricule, &actif)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrIntrouvable
	}
	if err != nil {
		return nil, err
	}
	if p.OrganismeID != nil && !actif.Bool {
		p.OrganismeID, p.Organisme, p.Taux, p.Matricule = nil, "", 0, ""
	}
	p.NomComplet = i.NomComplet()
	p.Age = i.Age(maintenant())
	return &p, nil
}

// Ligne est une ligne de facture.
type Ligne struct {
	Source       string `json:"source"` // consultation, examen, ordonnance, vente, sejour, acte
	SourceID     *int64 `json:"sourceId"`
	Code         string `json:"code"`
	Libelle      string `json:"libelle"`
	Quantite     int64  `json:"quantite"`
	PrixUnitaire int64  `json:"prixUnitaire"`
	Montant      int64  `json:"montant"`
}

// Cle désigne un élément à facturer.
type Cle struct {
	Source   string `json:"source"`
	SourceID int64  `json:"sourceId"`
}

// Element est ce qu'un patient doit encore : une consultation, un
// examen, une ordonnance délivrée, une vente au comptoir ou un séjour
// d'hospitalisation terminé.
type Element struct {
	Cle
	PatientID *int64  `json:"-"`
	Client    string  `json:"-"` // vente sans dossier
	Date      string  `json:"date"`
	Titre     string  `json:"titre"`
	Detail    string  `json:"detail"` // médecin, vendeur
	Lignes    []Ligne `json:"lignes"`
	Total     int64   `json:"total"`
}

// nonFacture : la source n'est sur aucune facture en cours (une facture
// annulée ou une pro forma ne compte pas).
func nonFacture(source, colonne string) string {
	return ` AND NOT EXISTS (SELECT 1 FROM lignes_facture lf JOIN factures f ON f.id = lf.facture_id
		WHERE lf.source = '` + source + `' AND lf.source_id = ` + colonne + ` AND f.statut NOT IN ('annulee', 'pro_forma'))`
}

// filtre restreint la recherche des éléments à facturer.
type filtre struct {
	patientID *int64 // un patient
	cle       *Cle   // un élément précis
}

// condition ajoute à une requête les conditions du filtre pour une
// source dont l'identifiant et le patient sont dans ces colonnes.
func (f filtre) condition(source, colID, colPatient string, args []any) (string, []any, bool) {
	sql := ""
	if f.cle != nil {
		if f.cle.Source != source {
			return "", nil, false
		}
		sql += ` AND ` + colID + ` = ?`
		args = append(args, f.cle.SourceID)
	}
	if f.patientID != nil {
		sql += ` AND ` + colPatient + ` = ?`
		args = append(args, *f.patientID)
	}
	return sql, args, true
}

// caisseDepuis renvoie le début de la caisse dans kassMedical+ : ce qui
// a été fait avant a été payé ailleurs.
func caisseDepuis(q requeteur) (string, error) {
	var d string
	err := q.QueryRow(`SELECT caisse_depuis FROM clinique LIMIT 1`).Scan(&d)
	return d, err
}

// chargerElements renvoie ce qui reste à facturer, du plus ancien au plus
// récent.
func chargerElements(q requeteur, f filtre) ([]Element, error) {
	depuis, err := caisseDepuis(q)
	if err != nil {
		return nil, err
	}
	res := []Element{}

	// Consultations : le prix du type de consultation, figé à l'arrivée.
	if cond, args, ok := f.condition("consultation", "p.id", "p.patient_id", []any{depuis}); ok {
		rows, err := q.Query(`SELECT p.id, p.patient_id, p.arrive_le, coalesce(t.nom, 'Consultation'),
			coalesce(u.nom_complet, ''), p.prix
			FROM passages p LEFT JOIN types_consultation t ON t.id = p.type_consultation_id
			LEFT JOIN utilisateurs u ON u.id = p.medecin_id
			WHERE p.prix > 0 AND p.statut != 'parti' AND p.arrive_le >= ?`+cond+nonFacture("consultation", "p.id"), args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var (
				e       Element
				patient int64
				nom     string
				prix    int64
			)
			if err := rows.Scan(&e.SourceID, &patient, &e.Date, &nom, &e.Detail, &prix); err != nil {
				rows.Close()
				return nil, err
			}
			e.Source, e.PatientID, e.Titre = "consultation", &patient, "Consultation"
			id := e.SourceID
			e.Lignes = []Ligne{{Source: "consultation", SourceID: &id, Libelle: nom, Quantite: 1, PrixUnitaire: prix, Montant: prix}}
			res = append(res, e)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}

	// Téléconsultations : le prix figé à la prise du rendez-vous, payé
	// avant l'appel.
	if cond, args, ok := f.condition("teleconsultation", "x.id", "x.patient_id", []any{depuis}); ok {
		rows, err := q.Query(`SELECT x.id, x.patient_id, x.cree_le, x.debut, coalesce(t.nom, 'Consultation'),
			coalesce(u.nom_complet, ''), x.prix
			FROM rendez_vous x LEFT JOIN types_consultation t ON t.id = x.type_consultation_id
			LEFT JOIN utilisateurs u ON u.id = x.medecin_id
			WHERE x.teleconsultation = 1 AND x.prix > 0 AND x.statut IN ('prevu', 'arrive') AND x.cree_le >= ?`+cond+
			nonFacture("teleconsultation", "x.id"), args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var (
				e          Element
				patient    int64
				debut, nom string
				prix       int64
			)
			if err := rows.Scan(&e.SourceID, &patient, &e.Date, &debut, &nom, &e.Detail, &prix); err != nil {
				rows.Close()
				return nil, err
			}
			e.Source, e.PatientID, e.Titre = "teleconsultation", &patient, "Téléconsultation"
			id := e.SourceID
			libelle := fmt.Sprintf("%s à distance, le %s/%s à %s", nom, debut[8:10], debut[5:7], debut[11:16])
			e.Lignes = []Ligne{{Source: "teleconsultation", SourceID: &id, Libelle: libelle, Quantite: 1, PrixUnitaire: prix, Montant: prix}}
			res = append(res, e)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}

	// Examens : le prix figé par le laboratoire à la prise en charge, ou
	// celui du catalogue si le patient paie avant le prélèvement.
	if cond, args, ok := f.condition("examen", "d.id", "d.patient_id", []any{depuis}); ok {
		rows, err := q.Query(`SELECT d.id, d.patient_id, d.demande_le, d.type, d.code, d.libelle, u.nom_complet,
			coalesce(a.prix, e.prix, 0) AS prix
			FROM demandes_examens d JOIN consultations c ON c.id = d.consultation_id
			JOIN utilisateurs u ON u.id = c.medecin_id
			LEFT JOIN analyses a ON a.demande_id = d.id
			LEFT JOIN examens e ON e.type = d.type AND e.code = d.code AND d.code != ''
			WHERE d.statut = 'demande' AND d.demande_le >= ? AND coalesce(a.prix, e.prix, 0) > 0`+cond+nonFacture("examen", "d.id"), args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var (
				e                Element
				patient          int64
				t, code, libelle string
				prix             int64
			)
			if err := rows.Scan(&e.SourceID, &patient, &e.Date, &t, &code, &libelle, &e.Detail, &prix); err != nil {
				rows.Close()
				return nil, err
			}
			e.Source, e.PatientID, e.Titre = "examen", &patient, "Examen de laboratoire"
			if t == "imagerie" {
				e.Titre = "Imagerie"
			}
			id := e.SourceID
			e.Lignes = []Ligne{{Source: "examen", SourceID: &id, Code: code, Libelle: libelle, Quantite: 1, PrixUnitaire: prix, Montant: prix}}
			res = append(res, e)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}

	// Ordonnances délivrées : les quantités et prix de la délivrance.
	if cond, args, ok := f.condition("ordonnance", "o.id", "o.patient_id", []any{depuis}); ok {
		rows, err := q.Query(`SELECT o.id, o.patient_id, o.delivree_le, u.nom_complet
			FROM ordonnances o JOIN utilisateurs u ON u.id = o.medecin_id
			WHERE o.statut IN ('delivree', 'partielle') AND o.delivree_le >= ?`+cond+nonFacture("ordonnance", "o.id"), args...)
		if err != nil {
			return nil, err
		}
		var ordonnances []Element
		for rows.Next() {
			var (
				e       Element
				patient int64
			)
			if err := rows.Scan(&e.SourceID, &patient, &e.Date, &e.Detail); err != nil {
				rows.Close()
				return nil, err
			}
			e.Source, e.PatientID, e.Titre = "ordonnance", &patient, "Médicaments délivrés"
			ordonnances = append(ordonnances, e)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
		for _, e := range ordonnances {
			if e.Lignes, err = lignesSource(q, `SELECT coalesce(p.code, ''), l.libelle, l.quantite_delivree, l.prix_unitaire
				FROM lignes_ordonnance l LEFT JOIN produits p ON p.id = l.produit_id
				WHERE l.ordonnance_id = ? AND l.quantite_delivree > 0 AND l.prix_unitaire > 0 ORDER BY l.ordre`,
				"ordonnance", e.SourceID, nil); err != nil {
				return nil, err
			}
			if len(e.Lignes) > 0 {
				res = append(res, e)
			}
		}
	}

	// Ventes au comptoir encore à encaisser.
	if cond, args, ok := f.condition("vente", "v.id", "v.patient_id", []any{depuis}); ok {
		rows, err := q.Query(`SELECT v.id, v.patient_id, v.client, v.vendue_le, v.vendue_par
			FROM ventes v WHERE v.statut = 'a_encaisser' AND v.vendue_le >= ?`+cond+nonFacture("vente", "v.id"), args...)
		if err != nil {
			return nil, err
		}
		var ventes []Element
		for rows.Next() {
			var e Element
			if err := rows.Scan(&e.SourceID, &e.PatientID, &e.Client, &e.Date, &e.Detail); err != nil {
				rows.Close()
				return nil, err
			}
			e.Source, e.Titre = "vente", fmt.Sprintf("Vente au comptoir n° %d", e.SourceID)
			ventes = append(ventes, e)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
		for _, e := range ventes {
			if e.Lignes, err = lignesSource(q, `SELECT p.code, p.nom, p.dosage, p.forme, l.quantite, l.prix_unitaire
				FROM lignes_vente l JOIN produits p ON p.id = l.produit_id WHERE l.vente_id = ? ORDER BY l.id`,
				"vente", e.SourceID, func(r *sql.Rows, l *Ligne) error {
					var p pharmacie.Produit
					err := r.Scan(&l.Code, &p.Nom, &p.Dosage, &p.Forme, &l.Quantite, &l.PrixUnitaire)
					l.Libelle = p.Libelle()
					return err
				}); err != nil {
				return nil, err
			}
			res = append(res, e)
		}
	}

	// Séjours terminés : les journées de chaque lit, au prix figé à
	// l'entrée dans le lit.
	if cond, args, ok := f.condition("sejour", "x.id", "x.patient_id", []any{depuis}); ok {
		rows, err := q.Query(`SELECT x.id, x.patient_id, x.sorti_le, x.numero, u.nom_complet
			FROM sejours x JOIN utilisateurs u ON u.id = x.medecin_id
			WHERE x.statut = 'sorti' AND x.sorti_le >= ?`+cond+nonFacture("sejour", "x.id"), args...)
		if err != nil {
			return nil, err
		}
		var sejours []Element
		for rows.Next() {
			var (
				e       Element
				patient int64
				numero  string
			)
			if err := rows.Scan(&e.SourceID, &patient, &e.Date, &numero, &e.Detail); err != nil {
				rows.Close()
				return nil, err
			}
			e.Source, e.PatientID, e.Titre = "sejour", &patient, "Hospitalisation "+numero
			sejours = append(sejours, e)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
		for _, e := range sejours {
			frais, err := hospitalisation.FraisSejour(q, e.SourceID)
			if err != nil {
				return nil, err
			}
			for _, fr := range frais {
				if fr.PrixJour == 0 {
					continue
				}
				id := e.SourceID
				e.Lignes = append(e.Lignes, Ligne{Source: "sejour", SourceID: &id,
					Libelle:  fmt.Sprintf("Journées d'hospitalisation, lit %s (%s)", fr.Lit, fr.Service),
					Quantite: fr.Jours, PrixUnitaire: fr.PrixJour, Montant: fr.Jours * fr.PrixJour})
			}
			if len(e.Lignes) > 0 {
				res = append(res, e)
			}
		}
	}

	for i := range res {
		for _, l := range res[i].Lignes {
			res[i].Total += l.Montant
		}
	}
	sort.SliceStable(res, func(i, j int) bool { return res[i].Date < res[j].Date })
	return res, nil
}

// lignesSource lit les lignes d'une ordonnance ou d'une vente. Sans
// lecture particulière, chaque rangée donne code, libellé, quantité et
// prix unitaire.
func lignesSource(q requeteur, requete, source string, id int64, lire func(*sql.Rows, *Ligne) error) ([]Ligne, error) {
	rows, err := q.Query(requete, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	res := []Ligne{}
	for rows.Next() {
		l := Ligne{Source: source, SourceID: &id}
		if lire != nil {
			err = lire(rows, &l)
		} else {
			err = rows.Scan(&l.Code, &l.Libelle, &l.Quantite, &l.PrixUnitaire)
		}
		if err != nil {
			return nil, err
		}
		l.Montant = l.Quantite * l.PrixUnitaire
		res = append(res, l)
	}
	return res, rows.Err()
}

// AFacturer renvoie ce qu'un patient doit encore.
func AFacturer(db *sql.DB, patientID int64) ([]Element, error) {
	return chargerElements(db, filtre{patientID: &patientID})
}

// Vente renvoie une vente au comptoir encore à encaisser, ou
// ErrIntrouvable.
func Vente(db *sql.DB, id int64) (*Element, error) {
	l, err := chargerElements(db, filtre{cle: &Cle{"vente", id}})
	if err != nil {
		return nil, err
	}
	if len(l) == 0 {
		return nil, ErrIntrouvable
	}
	return &l[0], nil
}

// Attente est une ligne de la file de la caisse : un patient (ou un
// client de la pharmacie) qui doit encore quelque chose.
type Attente struct {
	Patient *Patient `json:"patient"` // vide : vente sans dossier
	Client  string   `json:"client"`
	VenteID int64    `json:"venteId"`
	Titres  []string `json:"titres"` // « Consultation », « Imagerie »…
	Total   int64    `json:"total"`
	Depuis  string   `json:"depuis"`
}

// Tableau est la page d'accueil de la caisse.
type Tableau struct {
	Attente   []Attente      `json:"attente"`
	Compteurs map[string]any `json:"compteurs"`
	Taux      *Taux          `json:"taux"`
}

// LireTableau renvoie la file de la caisse (le plus ancien d'abord) et
// ses compteurs.
func LireTableau(db *sql.DB, caissierID int64) (*Tableau, error) {
	elements, err := chargerElements(db, filtre{})
	if err != nil {
		return nil, err
	}
	t := &Tableau{Attente: []Attente{}}
	index := map[int64]int{}
	for _, e := range elements {
		if e.PatientID == nil {
			t.Attente = append(t.Attente, Attente{Client: e.Client, VenteID: e.SourceID, Titres: []string{"Vente au comptoir"},
				Total: e.Total, Depuis: e.Date})
			continue
		}
		i, ok := index[*e.PatientID]
		if !ok {
			p, err := LirePatient(db, *e.PatientID)
			if err != nil {
				return nil, err
			}
			i = len(t.Attente)
			index[*e.PatientID] = i
			t.Attente = append(t.Attente, Attente{Patient: p, Depuis: e.Date})
		}
		a := &t.Attente[i]
		a.Total += e.Total
		titre := e.Titre
		if e.Source == "vente" {
			titre = "Vente au comptoir"
		}
		present := false
		for _, x := range a.Titres {
			present = present || x == titre
		}
		if !present {
			a.Titres = append(a.Titres, titre)
		}
	}

	debut, _ := debutDuJour(aujourdhui())
	var dues, encaisse, mien int64
	var nDues int
	if err := db.QueryRow(`SELECT count(*), coalesce(sum(part_patient - paye), 0) FROM factures
		WHERE statut IN ('a_payer', 'partielle')`).Scan(&nDues, &dues); err != nil {
		return nil, err
	}
	if err := db.QueryRow(`SELECT coalesce(sum(montant), 0), coalesce(sum(CASE WHEN caissier_id = ? THEN montant END), 0)
		FROM paiements WHERE le >= ?`, caissierID, debut).Scan(&encaisse, &mien); err != nil {
		return nil, err
	}
	t.Compteurs = map[string]any{
		"attente": len(t.Attente), "dues": nDues, "montantDues": dues,
		"encaisseAujourdhui": encaisse, "monEncaisse": mien,
	}
	if t.Taux, err = TauxDuJour(db); err != nil {
		return nil, err
	}
	return t, nil
}
