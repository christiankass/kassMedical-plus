package caisse

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/audit"
	"github.com/christiankass/kassmedical-plus/internal/paiement"
)

// Mobile Money à la caisse (V2, étape 2). Le caissier saisit le numéro
// du patient et le montant ; le patient valide sur son téléphone ; quand
// le prestataire confirme, le reçu R26- est fait tout seul, comme pour
// un paiement en espèces. Le serveur continue de suivre la demande même
// si le caissier a quitté l'écran (SuivreTout).

// NouveauMobile est une demande Mobile Money pour une facture.
type NouveauMobile struct {
	Telephone string `json:"telephone"`
	Montant   int64  `json:"montant"` // dans la monnaie choisie, sans centimes
	Monnaie   string `json:"monnaie"` // vide : monnaie principale
}

// enAttenteMobile dit si une demande attend la validation du patient pour
// cette facture : rien d'autre ne s'encaisse pendant ce temps.
func enAttenteMobile(q requeteur, factureID int64) (bool, error) {
	var n int
	err := q.QueryRow(`SELECT count(*) FROM paiements_mobiles WHERE facture_id = ? AND statut = 'en_attente'`, factureID).Scan(&n)
	return n > 0, err
}

var errMobileEnCours = ErreurSaisie("Une demande Mobile Money attend la validation du patient. Attendez sa réponse avant d'encaisser autrement.")

// DemanderMobile envoie la demande de paiement au téléphone du patient.
func DemanderMobile(ctx context.Context, db *sql.DB, factureID int64, n NouveauMobile, a Auteur) (paiement.Paiement, error) {
	return demanderMobile(ctx, db, factureID, n, a, "")
}

func demanderMobile(ctx context.Context, db *sql.DB, factureID int64, n NouveauMobile, a Auteur, reference string) (paiement.Paiement, error) {
	var (
		statut            string
		partPatient, paye int64
	)
	err := db.QueryRow(`SELECT statut, part_patient, paye FROM factures WHERE id = ?`, factureID).Scan(&statut, &partPatient, &paye)
	if errors.Is(err, sql.ErrNoRows) {
		return paiement.Paiement{}, ErrIntrouvable
	}
	if err != nil {
		return paiement.Paiement{}, err
	}
	switch statut {
	case "pro_forma":
		return paiement.Paiement{}, ErreurSaisie("Une pro forma est un devis : elle ne s'encaisse pas.")
	case "payee":
		return paiement.Paiement{}, ErreurSaisie("Cette facture est déjà payée.")
	case "annulee":
		return paiement.Paiement{}, ErreurSaisie("Cette facture est annulée.")
	}
	if n.Montant <= 0 || n.Montant > MontantMax {
		return paiement.Paiement{}, ErreurSaisie("Écrivez le montant à payer par Mobile Money.")
	}
	reste := partPatient - paye
	var principale, secondaire string
	if err := db.QueryRow(`SELECT monnaie, monnaie_secondaire FROM clinique LIMIT 1`).Scan(&principale, &secondaire); err != nil {
		return paiement.Paiement{}, err
	}
	if n.Monnaie == "" {
		n.Monnaie = principale
	}
	taux := 1.0
	valeur := n.Montant
	switch {
	case n.Monnaie == principale:
		if valeur > reste {
			return paiement.Paiement{}, ErreurSaisie("Par Mobile Money, le montant ne peut pas dépasser le reste à payer.")
		}
	case secondaire != "" && n.Monnaie == secondaire:
		t, err := TauxDuJour(db)
		if err != nil {
			return paiement.Paiement{}, err
		}
		if t == nil {
			return paiement.Paiement{}, ErreurSaisie("Saisissez d'abord le taux de change du jour.")
		}
		taux = t.Taux
		valeur = int64(math.Round(float64(n.Montant) * taux))
		// Le Mobile Money se paie en unités entières : on accepte de
		// dépasser le reste de moins d'une unité (9 USD pour 25 000 FC).
		if float64(valeur-reste) >= taux {
			return paiement.Paiement{}, ErreurSaisie("Par Mobile Money, le montant ne peut pas dépasser le reste à payer.")
		}
		valeur = min(valeur, reste)
	default:
		return paiement.Paiement{}, ErreurSaisie("Monnaie non acceptée à la caisse.")
	}
	return paiement.Demander(ctx, db, paiement.Demande{Objet: "facture", Telephone: n.Telephone, Montant: n.Montant,
		Monnaie: n.Monnaie, Auteur: a.Nom, FactureID: factureID, CaissierID: a.ID, Valeur: valeur, Taux: taux, Reference: reference})
}

// Paiement depuis l'espace patient (V2, étape 3). Le patient règle une de
// ses factures avec son téléphone. Sur le serveur en ligne, la demande
// attend que le serveur de la clinique vienne la chercher (voir
// synchro.DemandesEnLigne) ; elle arrive ici avec sa référence.

// AuteurEspace est le nom porté par les demandes et les reçus faits
// depuis l'espace patient.
const AuteurEspace = "Espace patient"

// DemandesParHeure limite les demandes d'un patient : on ne peut pas
// faire sonner un téléphone sans fin depuis l'espace patient.
const DemandesParHeure = 5

// ErrTropDeDemandes : le patient a fait trop de demandes en une heure.
var ErrTropDeDemandes = ErreurSaisie("Trop de demandes de paiement en une heure. Réessayez plus tard ou payez à la caisse.")

// VerifierPourPatient vérifie qu'une facture peut être payée par le
// patient depuis son espace : la sienne, à payer, et le paiement ouvert
// par la clinique.
func VerifierPourPatient(db *sql.DB, patientID, factureID int64) error {
	var (
		pid    sql.NullInt64
		statut string
		reste  int64
		ouvert bool
	)
	err := db.QueryRow(`SELECT patient_id, statut, part_patient - paye FROM factures WHERE id = ?`, factureID).Scan(&pid, &statut, &reste)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (!pid.Valid || pid.Int64 != patientID)) {
		return ErrIntrouvable
	}
	if err != nil {
		return err
	}
	if err := db.QueryRow(`SELECT paiement_patients FROM clinique LIMIT 1`).Scan(&ouvert); err != nil {
		return err
	}
	switch {
	case !ouvert:
		return ErreurSaisie("La clinique ne propose pas encore le paiement depuis l'espace patient. Payez à la caisse.")
	case statut == "pro_forma":
		return ErreurSaisie("Une pro forma est un devis : elle ne se paie pas.")
	case statut == "annulee":
		return ErrIntrouvable
	case statut == "payee" || reste <= 0:
		return ErreurSaisie("Cette facture est déjà payée.")
	}
	return nil
}

// DemanderMobilePatient envoie la demande de paiement d'une facture faite
// par le patient lui-même. reference est vide sur le serveur de la
// clinique ; c'est celle de la demande en ligne sinon.
func DemanderMobilePatient(ctx context.Context, db *sql.DB, patientID, factureID int64, n NouveauMobile, reference string) (paiement.Paiement, error) {
	if err := VerifierPourPatient(db, patientID, factureID); err != nil {
		return paiement.Paiement{}, err
	}
	if reference == "" {
		var recentes int
		depuis := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
		if err := db.QueryRow(`SELECT count(*) FROM paiements_mobiles m JOIN factures f ON f.id = m.facture_id
			WHERE f.patient_id = ? AND m.caissier_id IS NULL AND m.cree_le > ?`, patientID, depuis).Scan(&recentes); err != nil {
			return paiement.Paiement{}, err
		}
		if recentes >= DemandesParHeure {
			return paiement.Paiement{}, ErrTropDeDemandes
		}
	}
	var numero string
	_ = db.QueryRow(`SELECT numero FROM patients WHERE id = ?`, patientID).Scan(&numero)
	return demanderMobile(ctx, db, factureID, n, Auteur{Nom: AuteurEspace + " (" + numero + ")"}, reference)
}

// SuivreMobile redemande l'état d'une demande et, quand le patient a
// payé, fait le reçu une seule fois.
func SuivreMobile(ctx context.Context, db *sql.DB, id int64) (paiement.Paiement, error) {
	p, err := paiement.Actualiser(ctx, db, id)
	if err != nil {
		return p, err
	}
	if p.Objet == "facture" && p.Statut == paiement.StatutPaye && p.PaiementID == 0 && p.Motif == "" {
		numero, err := encaisserMobile(db, p)
		if err != nil {
			return p, err
		}
		if numero != "" {
			var facture string
			_ = db.QueryRow(`SELECT numero FROM factures WHERE id = ?`, p.FactureID).Scan(&facture)
			audit.Enregistrer(db, audit.Entree{Identifiant: p.CreePar, Action: audit.Encaissement, Cible: numero,
				Details: fmt.Sprintf("facture %s, %d %s par Mobile Money (%s), confirmé par %s", facture, p.Montant, p.Monnaie,
					p.Telephone, detailMobile(p))})
		}
		return paiement.Lire(db, id)
	}
	return p, nil
}

// SuivreTout suit toutes les demandes pas encore terminées de la
// clinique. Le serveur l'appelle régulièrement.
func SuivreTout(ctx context.Context, db *sql.DB) error {
	ids, err := paiement.EnAttente(db)
	if err != nil {
		return err
	}
	// Une confirmation arrivée pendant une panne a pu laisser un paiement
	// confirmé sans reçu : on le rattrape aussi.
	rows, err := db.Query(`SELECT id FROM paiements_mobiles WHERE objet = 'facture' AND statut = 'paye'
		AND paiement_id IS NULL AND motif = ''`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	for _, id := range ids {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if _, err := SuivreMobile(ctx, db, id); err != nil {
			return err
		}
	}
	return nil
}

// ARembourser : l'argent est arrivé alors que la facture était déjà
// réglée ou annulée.
const ARembourser = "Reçu alors que la facture était déjà réglée ou annulée : à rembourser au patient."

// encaisserMobile fait le reçu d'une demande confirmée et renvoie son
// numéro (vide si rien n'a été encaissé).
func encaisserMobile(db *sql.DB, p paiement.Paiement) (string, error) {
	tx, err := db.Begin()
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var (
		dejaFait          bool
		caissierID        sql.NullInt64 // vide : payé par le patient depuis son espace
		taux              float64
		statut, echeance  string
		partPatient, paye int64
	)
	if err := tx.QueryRow(`SELECT paiement_id IS NOT NULL OR motif != '', caissier_id, taux FROM paiements_mobiles WHERE id = ?`, p.ID).
		Scan(&dejaFait, &caissierID, &taux); err != nil {
		return "", err
	}
	if dejaFait {
		return "", nil
	}
	if err := tx.QueryRow(`SELECT statut, part_patient, paye, echeance FROM factures WHERE id = ?`, p.FactureID).
		Scan(&statut, &partPatient, &paye, &echeance); err != nil {
		return "", err
	}
	montant := min(p.Valeur, partPatient-paye)
	if statut == "annulee" || statut == "pro_forma" || montant <= 0 {
		if _, err := tx.Exec(`UPDATE paiements_mobiles SET motif = ? WHERE id = ?`, ARembourser, p.ID); err != nil {
			return "", err
		}
		return "", tx.Commit()
	}
	nouveauStatut := "partielle"
	if paye+montant == partPatient {
		nouveauStatut, echeance = "payee", ""
	}
	numero, err := nouveauNumero(tx, "paiements", "R")
	if err != nil {
		return "", err
	}
	res, err := tx.Exec(`INSERT INTO paiements (facture_id, numero, montant, mode, monnaie, recu, taux, rendu, motif, le, caissier_id, par)
		VALUES (?, ?, ?, 'mobile', ?, ?, ?, 0, ?, ?, ?, ?)`, p.FactureID, numero, montant, p.Monnaie, p.Montant*100, taux,
		detailMobile(p), horodatage(), caissierID, p.CreePar)
	if err != nil {
		return "", err
	}
	paiementID, _ := res.LastInsertId()
	if _, err := tx.Exec(`UPDATE factures SET paye = paye + ?, statut = ?, echeance = ? WHERE id = ?`,
		montant, nouveauStatut, echeance, p.FactureID); err != nil {
		return "", err
	}
	if nouveauStatut == "payee" {
		if err := marquerVentes(tx, p.FactureID, "payee"); err != nil {
			return "", err
		}
	}
	if _, err := tx.Exec(`UPDATE paiements_mobiles SET paiement_id = ? WHERE id = ?`, paiementID, p.ID); err != nil {
		return "", err
	}
	return numero, tx.Commit()
}

// detailMobile est la ligne montrée sous le reçu : « Vodacom M-Pesa,
// réf. MP261030.0915 ».
func detailMobile(p paiement.Paiement) string {
	if p.RefOperateur == "" {
		return p.NomOperateur
	}
	return p.NomOperateur + ", réf. " + p.RefOperateur
}

// MobilesDeLaFacture renvoie les demandes Mobile Money d'une facture, la
// plus récente d'abord.
func MobilesDeLaFacture(db *sql.DB, factureID int64) ([]paiement.Paiement, error) {
	return paiement.DeLaFacture(db, factureID)
}
