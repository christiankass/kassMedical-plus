package caisse

import (
	"database/sql"
	"errors"
)

// Téléconsultation (V2, étape 8) : elle se paie avant l'appel. La facture
// est faite dès la prise du rendez-vous ; le patient la paie depuis son
// espace (Mobile Money) ou à la caisse, et l'appel s'ouvre ensuite.

// PaiementTeleconsultation dit où en est le paiement d'une téléconsultation.
type PaiementTeleconsultation struct {
	FactureID int64  `json:"factureId"` // 0 : pas encore de facture
	Numero    string `json:"numero"`
	Reste     int64  `json:"reste"`
	Monnaie   string `json:"monnaie"`
	Paye      bool   `json:"paye"`
}

// EtatTeleconsultation renvoie l'état du paiement d'un rendez-vous en
// téléconsultation de ce prix, ou nil s'il n'y a rien à payer.
func EtatTeleconsultation(q requeteur, rdvID, prix int64) (*PaiementTeleconsultation, error) {
	if prix <= 0 {
		return nil, nil
	}
	p := PaiementTeleconsultation{Reste: prix}
	if err := q.QueryRow(`SELECT monnaie FROM clinique LIMIT 1`).Scan(&p.Monnaie); err != nil {
		return nil, err
	}
	var statut string
	err := q.QueryRow(`SELECT f.id, f.numero, f.statut, f.part_patient - f.paye FROM factures f
		JOIN lignes_facture lf ON lf.facture_id = f.id
		WHERE lf.source = 'teleconsultation' AND lf.source_id = ? AND f.statut NOT IN ('annulee', 'pro_forma')
		ORDER BY f.id DESC LIMIT 1`, rdvID).Scan(&p.FactureID, &p.Numero, &statut, &p.Reste)
	if errors.Is(err, sql.ErrNoRows) {
		return &p, nil
	}
	if err != nil {
		return nil, err
	}
	if p.Reste < 0 {
		p.Reste = 0
	}
	p.Paye = statut == "payee" || p.Reste == 0
	return &p, nil
}

// FacturerTeleconsultation fait la facture d'un rendez-vous en
// téléconsultation (au prix figé à sa prise), s'il y a quelque chose à
// payer et qu'elle n'existe pas encore.
func FacturerTeleconsultation(db *sql.DB, rdvID int64, a Auteur) (*Facture, error) {
	l, err := chargerElements(db, filtre{cle: &Cle{Source: "teleconsultation", SourceID: rdvID}})
	if err != nil || len(l) == 0 {
		return nil, err
	}
	return Creer(db, NouvelleFacture{PatientID: l[0].PatientID, Elements: []Cle{l[0].Cle}}, a)
}

// AnnulerTeleconsultation annule la facture pas encore payée d'un
// rendez-vous annulé. Une facture déjà payée (même en partie) reste : le
// remboursement se fait à la caisse. Elle renvoie la facture qui reste à
// rembourser, ou nil.
func AnnulerTeleconsultation(db *sql.DB, rdvID int64, a Auteur) (*PaiementTeleconsultation, error) {
	var id, paye int64
	var numero string
	err := db.QueryRow(`SELECT f.id, f.numero, f.paye FROM factures f JOIN lignes_facture lf ON lf.facture_id = f.id
		WHERE lf.source = 'teleconsultation' AND lf.source_id = ? AND f.statut NOT IN ('annulee', 'pro_forma')
		ORDER BY f.id DESC LIMIT 1`, rdvID).Scan(&id, &numero, &paye)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if paye > 0 {
		return &PaiementTeleconsultation{FactureID: id, Numero: numero, Paye: true}, nil
	}
	if _, err := Annuler(db, id, "Téléconsultation annulée", a); err != nil {
		if errors.Is(err, errMobileEnCours) {
			return &PaiementTeleconsultation{FactureID: id, Numero: numero}, nil
		}
		return nil, err
	}
	return nil, nil
}
