package pharmacie

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// LigneVente est un produit vendu au comptoir.
type LigneVente struct {
	ProduitID    int64  `json:"produitId"`
	Libelle      string `json:"libelle"`
	Unite        string `json:"unite"`
	Quantite     int64  `json:"quantite"`
	PrixUnitaire int64  `json:"prixUnitaire"`
}

// Vente est une vente au comptoir. Elle est encaissée à la caisse
// (étape 9) : en attendant, elle reste « à encaisser ».
type Vente struct {
	ID        int64        `json:"id"`
	Client    string       `json:"client"`
	PatientID *int64       `json:"patientId"`
	Total     int64        `json:"total"`
	Statut    string       `json:"statut"` // a_encaisser, payee, annulee
	VendueLe  string       `json:"vendueLe"`
	VenduePar string       `json:"venduePar"`
	Lignes    []LigneVente `json:"lignes"`
}

// NouvelleVente est une vente à enregistrer.
type NouvelleVente struct {
	Client    string       `json:"client"`
	PatientID *int64       `json:"patientId"`
	Lignes    []LigneVente `json:"lignes"`
}

// Vendre enregistre une vente au comptoir : le stock baisse et les prix
// du catalogue sont figés.
func Vendre(db *sql.DB, v NouvelleVente, par string) (*Vente, error) {
	v.Client = strings.Join(strings.Fields(v.Client), " ")
	if utf8.RuneCountInString(v.Client) > 120 {
		return nil, ErreurSaisie("Le nom du client est trop long.")
	}
	if len(v.Lignes) == 0 {
		return nil, ErreurSaisie("Ajoutez au moins un produit.")
	}
	if len(v.Lignes) > MaxLignes {
		return nil, ErreurSaisie(fmt.Sprintf("%d produits au maximum par vente.", MaxLignes))
	}
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if v.PatientID != nil {
		var nom, postNom, prenom string
		err := tx.QueryRow(`SELECT nom, post_nom, prenom FROM patients WHERE id = ?`, *v.PatientID).Scan(&nom, &postNom, &prenom)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErreurSaisie("Patient inconnu.")
		}
		if err != nil {
			return nil, err
		}
	}
	now := horodatage()
	res, err := tx.Exec(`INSERT INTO ventes (client, patient_id, total, vendue_le, vendue_par) VALUES (?, ?, 0, ?, ?)`,
		v.Client, v.PatientID, now, par)
	if err != nil {
		return nil, err
	}
	venteID, _ := res.LastInsertId()
	vus := map[int64]bool{}
	var total int64
	for _, l := range v.Lignes {
		if vus[l.ProduitID] {
			return nil, ErreurSaisie("Un même produit apparaît deux fois : regroupez les quantités sur une ligne.")
		}
		vus[l.ProduitID] = true
		if l.Quantite <= 0 {
			return nil, ErreurSaisie("Chaque quantité doit être supérieure à zéro.")
		}
		var prix int64
		var actif bool
		err := tx.QueryRow(`SELECT prix_vente, actif FROM produits WHERE id = ?`, l.ProduitID).Scan(&prix, &actif)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && !actif) {
			return nil, ErreurSaisie("Un des produits n'est plus au catalogue.")
		}
		if err != nil {
			return nil, err
		}
		if err := sortir(tx, l.ProduitID, l.Quantite, "vente", nil, &venteID, par, now); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(`INSERT INTO lignes_vente (vente_id, produit_id, quantite, prix_unitaire) VALUES (?, ?, ?, ?)`,
			venteID, l.ProduitID, l.Quantite, prix); err != nil {
			return nil, err
		}
		total += prix * l.Quantite
	}
	if _, err := tx.Exec(`UPDATE ventes SET total = ? WHERE id = ?`, total, venteID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return LireVente(db, venteID)
}

// LireVente renvoie une vente et ses lignes.
func LireVente(db *sql.DB, id int64) (*Vente, error) {
	var v Vente
	err := db.QueryRow(`SELECT id, client, patient_id, total, statut, vendue_le, vendue_par FROM ventes WHERE id = ?`, id).
		Scan(&v.ID, &v.Client, &v.PatientID, &v.Total, &v.Statut, &v.VendueLe, &v.VenduePar)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrIntrouvable
	}
	if err != nil {
		return nil, err
	}
	rows, err := db.Query(`SELECT l.produit_id, p.nom, p.dosage, p.forme, p.unite, l.quantite, l.prix_unitaire
		FROM lignes_vente l JOIN produits p ON p.id = l.produit_id WHERE l.vente_id = ? ORDER BY l.id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	v.Lignes = []LigneVente{}
	for rows.Next() {
		var l LigneVente
		var p Produit
		if err := rows.Scan(&l.ProduitID, &p.Nom, &p.Dosage, &p.Forme, &l.Unite, &l.Quantite, &l.PrixUnitaire); err != nil {
			return nil, err
		}
		l.Libelle = p.Libelle()
		v.Lignes = append(v.Lignes, l)
	}
	return &v, rows.Err()
}

// VentesDepuis renvoie les ventes faites depuis « depuis » (horodatage
// RFC 3339), la plus récente d'abord.
func VentesDepuis(db *sql.DB, depuis string) ([]Vente, error) {
	rows, err := db.Query(`SELECT id FROM ventes WHERE vendue_le >= ? ORDER BY id DESC LIMIT 200`, depuis)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	res := []Vente{}
	for _, id := range ids {
		v, err := LireVente(db, id)
		if err != nil {
			return nil, err
		}
		res = append(res, *v)
	}
	return res, nil
}
