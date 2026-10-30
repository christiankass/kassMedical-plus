package serveur

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/audit"
	"github.com/christiankass/kassmedical-plus/internal/caisse"
	"github.com/christiankass/kassmedical-plus/internal/clinique"
	"github.com/christiankass/kassmedical-plus/internal/paiement"
	"github.com/christiankass/kassmedical-plus/internal/parametres"
	"github.com/christiankass/kassmedical-plus/internal/plateforme"
	"github.com/christiankass/kassmedical-plus/internal/synchro"
)

// Paiement depuis l'espace patient (V2, étape 3).
//
// Sur le serveur de la clinique, la demande part tout de suite au
// prestataire, comme à la caisse. Sur le serveur en ligne, qui n'a pas le
// jeton du compte de paiement, elle est notée et attend que le serveur de
// la clinique vienne la chercher (RelayerEnBoucle) ; le patient suit
// ensuite ce que la clinique en redit.

// SuiviPatient est ce que le patient voit de sa demande.
type SuiviPatient struct {
	Reference string `json:"reference"`
	FactureID int64  `json:"factureId"`
	Statut    string `json:"statut"` // nouvelle, en_attente, paye, echoue, a_verifier, refusee
	Motif     string `json:"motif"`
	Montant   int64  `json:"montant"`
	Monnaie   string `json:"monnaie"`
	Telephone string `json:"telephone"`
	Operateur string `json:"operateur"`
}

func suiviDePaiement(p paiement.Paiement) SuiviPatient {
	return SuiviPatient{Reference: p.Reference, FactureID: p.FactureID, Statut: p.Statut, Motif: p.Motif, Montant: p.Montant,
		Monnaie: p.Monnaie, Telephone: p.Telephone, Operateur: p.NomOperateur}
}

func suiviDeDemande(d synchro.DemandeEnLigne) SuiviPatient {
	return SuiviPatient{Reference: d.Reference, FactureID: d.FactureID, Statut: d.Statut, Motif: d.Motif, Montant: d.Montant,
		Monnaie: d.Monnaie, Telephone: d.Telephone, Operateur: d.Operateur}
}

// paiementPossible dit si le patient peut payer depuis son espace, et en
// quelles monnaies (la monnaie secondaire seulement avec le taux du jour).
func paiementPossible(db *sql.DB) (bool, []string, error) {
	oui, err := paiement.EspacePatient(db)
	if err != nil || !oui {
		return false, []string{}, err
	}
	c, err := parametres.LireCoordonnees(db)
	if err != nil {
		return false, nil, err
	}
	monnaies := []string{c.Monnaie}
	if c.MonnaieSecondaire != "" {
		if t, err := caisse.TauxDuJour(db); err == nil && t != nil {
			monnaies = append(monnaies, c.MonnaieSecondaire)
		}
	}
	return true, monnaies, nil
}

// infosPaiementPatient complète la réponse « moi » du patient.
func infosPaiementPatient(db *sql.DB) map[string]any {
	oui, monnaies, err := paiementPossible(db)
	if err != nil {
		log.Printf("paiement depuis l'espace patient : %v", err)
	}
	rep := map[string]any{"possible": oui, "monnaies": monnaies}
	if oui {
		if t, err := caisse.TauxDuJour(db); err == nil && t != nil {
			rep["taux"] = t.Taux
		}
	}
	return rep
}

func (s *Serveur) resultatPaiementPatient(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, caisse.ErrIntrouvable), errors.Is(err, paiement.ErrIntrouvable), errors.Is(err, sql.ErrNoRows):
		erreur(w, http.StatusNotFound, "Facture introuvable.")
		return false
	case errors.Is(err, synchro.ErrTropDeDemandes):
		erreur(w, http.StatusTooManyRequests, string(caisse.ErrTropDeDemandes))
		return false
	case errors.Is(err, synchro.ErrDemandeEnCours), errors.Is(err, paiement.ErrDejaEnAttente):
		erreur(w, http.StatusBadRequest, "Une demande de paiement attend déjà pour cette facture. Regardez votre téléphone.")
		return false
	}
	return s.resultatMobile(w, err)
}

// payerFacturePatient envoie (ou note, en ligne) la demande de paiement
// d'une facture faite par le patient connecté.
func (s *Serveur) payerFacturePatient(w http.ResponseWriter, r *http.Request) {
	id, ok := idChemin2(w, r, "id")
	if !ok {
		return
	}
	var req caisse.NouveauMobile
	if !lireJSON(w, r, &req) {
		return
	}
	se := sessionPatientDe(r)
	db := se.clinique.DB
	if !s.EnLigne {
		p, err := caisse.DemanderMobilePatient(r.Context(), db, se.patientID, id, req, "")
		if !s.resultatPaiementPatient(w, err) {
			return
		}
		var numero, facture string
		_ = db.QueryRow(`SELECT numero FROM patients WHERE id = ?`, se.patientID).Scan(&numero)
		_ = db.QueryRow(`SELECT numero FROM factures WHERE id = ?`, id).Scan(&facture)
		s.tracerEspace(r, se.clinique, audit.Entree{Identifiant: "patient " + numero, Action: audit.DemandeMobile, Cible: facture,
			Details: fmt.Sprintf("%d %s demandés au %s (%s) depuis l'espace patient", p.Montant, p.Monnaie, p.Telephone, p.NomOperateur)})
		envoyerStatut(w, http.StatusCreated, suiviDePaiement(p))
		return
	}
	d, err := demanderEnLigne(db, se.patientID, id, req)
	if !s.resultatPaiementPatient(w, err) {
		return
	}
	envoyerStatut(w, http.StatusCreated, suiviDeDemande(d))
}

// demanderEnLigne vérifie la demande sur la copie des données, puis la
// note pour le serveur de la clinique, qui refera les mêmes vérifications
// sur ses données à jour avant de l'envoyer.
func demanderEnLigne(db *sql.DB, patientID, factureID int64, n caisse.NouveauMobile) (synchro.DemandeEnLigne, error) {
	if err := caisse.VerifierPourPatient(db, patientID, factureID); err != nil {
		return synchro.DemandeEnLigne{}, err
	}
	var enCours int
	if err := db.QueryRow(`SELECT count(*) FROM paiements_mobiles WHERE facture_id = ? AND statut = 'en_attente'`, factureID).
		Scan(&enCours); err != nil {
		return synchro.DemandeEnLigne{}, err
	}
	if enCours > 0 {
		return synchro.DemandeEnLigne{}, synchro.ErrDemandeEnCours
	}
	_, monnaies, err := paiementPossible(db)
	if err != nil {
		return synchro.DemandeEnLigne{}, err
	}
	if n.Monnaie == "" {
		n.Monnaie = monnaies[0]
	}
	var reste int64
	if err := db.QueryRow(`SELECT part_patient - paye FROM factures WHERE id = ?`, factureID).Scan(&reste); err != nil {
		return synchro.DemandeEnLigne{}, err
	}
	plafond := reste
	switch {
	case n.Monnaie == monnaies[0]:
	case len(monnaies) > 1 && n.Monnaie == monnaies[1]:
		t, err := caisse.TauxDuJour(db)
		if err != nil || t == nil {
			return synchro.DemandeEnLigne{}, caisse.ErreurSaisie("Choisissez la monnaie du paiement.")
		}
		plafond = int64(math.Ceil(float64(reste) / t.Taux))
	default:
		return synchro.DemandeEnLigne{}, caisse.ErreurSaisie("Choisissez la monnaie du paiement.")
	}
	if n.Montant <= 0 {
		return synchro.DemandeEnLigne{}, caisse.ErreurSaisie("Écrivez le montant à payer.")
	}
	if n.Montant > plafond {
		return synchro.DemandeEnLigne{}, caisse.ErreurSaisie("Le montant ne peut pas dépasser le reste à payer.")
	}
	tel, err := paiement.TelephoneDe(db, n.Telephone)
	if err != nil {
		return synchro.DemandeEnLigne{}, err
	}
	return synchro.NouvelleDemandeEnLigne(db, patientID, factureID, tel, n.Montant, n.Monnaie, caisse.DemandesParHeure)
}

// suivrePaiementPatient dit où en est une demande du patient.
func (s *Serveur) suivrePaiementPatient(w http.ResponseWriter, r *http.Request) {
	se := sessionPatientDe(r)
	ref := r.PathValue("ref")
	if s.EnLigne {
		d, err := synchro.LireDemandeEnLigne(se.clinique.DB, se.patientID, ref)
		if !s.resultatPaiementPatient(w, err) {
			return
		}
		envoyer(w, suiviDeDemande(d))
		return
	}
	p, err := paiementDuPatient(se.clinique.DB, se.patientID, ref)
	if !s.resultatPaiementPatient(w, err) {
		return
	}
	if p.Statut == paiement.StatutEnAttente || p.Statut == paiement.StatutAVerifier {
		if p, err = caisse.SuivreMobile(r.Context(), se.clinique.DB, p.ID); !s.resultatPaiementPatient(w, err) {
			return
		}
	}
	envoyer(w, suiviDePaiement(p))
}

// paiementDuPatient renvoie une demande faite pour une facture du patient.
func paiementDuPatient(db *sql.DB, patientID int64, reference string) (paiement.Paiement, error) {
	p, err := paiement.ParReference(db, reference)
	if err != nil {
		return p, err
	}
	var pid sql.NullInt64
	if err := db.QueryRow(`SELECT patient_id FROM factures WHERE id = ?`, p.FactureID).Scan(&pid); err != nil || !pid.Valid || pid.Int64 != patientID {
		return paiement.Paiement{}, paiement.ErrIntrouvable
	}
	return p, nil
}

// demandeEnCoursPatient renvoie la demande pas encore terminée d'une
// facture du patient, pour la retrouver en rouvrant la page.
func (s *Serveur) demandeEnCoursPatient(db *sql.DB, patientID, factureID int64) (*SuiviPatient, error) {
	if s.EnLigne {
		d, err := synchro.DemandeEnCours(db, patientID, factureID)
		if err != nil || d == nil {
			return nil, err
		}
		x := suiviDeDemande(*d)
		return &x, nil
	}
	l, err := paiement.DeLaFacture(db, factureID)
	if err != nil {
		return nil, err
	}
	for _, p := range l {
		if p.Statut == paiement.StatutEnAttente {
			x := suiviDePaiement(p)
			return &x, nil
		}
	}
	return nil, nil
}

// ---------- Serveur de la clinique : relais des demandes en ligne ----------

// IntervalleRelais est le temps entre deux passages chez le serveur en
// ligne pour prendre les demandes des patients.
const IntervalleRelais = 5 * time.Second

// RelayerEnBoucle prend régulièrement, pour chaque clinique qui propose
// le paiement depuis l'espace patient, les demandes faites en ligne.
func (s *Serveur) RelayerEnBoucle(ctx context.Context) {
	for {
		codes, err := s.Cliniques.Codes()
		if err == nil {
			for _, code := range codes {
				if err := s.relayerClinique(ctx, code); err != nil && !errors.Is(err, context.Canceled) {
					log.Printf("paiements de l'espace patient en ligne de %s : %v", code, err)
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(IntervalleRelais):
		}
	}
}

func (s *Serveur) relayerClinique(ctx context.Context, code string) error {
	c, err := s.Cliniques.Ouvrir(code)
	if err != nil {
		return err
	}
	if oui, err := paiement.EspacePatient(c.DB); err != nil || !oui {
		return err
	}
	if desactivee, err := clinique.Desactivee(c.DB); err != nil || desactivee {
		return err
	}
	if suspendue, _, err := synchro.Suspendue(c.DB); err != nil || suspendue {
		return err
	}
	demandes, err := synchro.DemandesEnLigne(ctx, clientSynchro, c.DB, code, nil)
	if err != nil || len(demandes) == 0 {
		return err
	}
	etats := make([]synchro.EtatDemande, 0, len(demandes))
	for _, d := range demandes {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		e, err := prendreDemande(ctx, c.DB, d)
		if err != nil {
			log.Printf("demande en ligne %s : %v", d.Reference, err)
			continue // réessayée au passage suivant
		}
		etats = append(etats, e)
	}
	_, err = synchro.DemandesEnLigne(ctx, clientSynchro, c.DB, code, etats)
	return err
}

// prendreDemande envoie au prestataire une demande faite en ligne (une
// seule fois : la référence est la même), ou redit où elle en est.
func prendreDemande(ctx context.Context, db *sql.DB, d synchro.DemandeEnLigne) (synchro.EtatDemande, error) {
	e := synchro.EtatDemande{Reference: d.Reference}
	p, err := paiementDuPatient(db, d.PatientID, d.Reference)
	switch {
	case err == nil:
		if p.Statut == paiement.StatutEnAttente || p.Statut == paiement.StatutAVerifier {
			if p, err = caisse.SuivreMobile(ctx, db, p.ID); err != nil {
				return e, err
			}
		}
	case !errors.Is(err, paiement.ErrIntrouvable):
		return e, err
	case d.Statut != synchro.DemandeNouvelle:
		// Le serveur en ligne la croit envoyée, mais elle n'est pas ici
		// (sauvegarde restaurée…) : on ne la renvoie pas.
		e.Statut, e.Motif = synchro.DemandeRefusee, "Demande introuvable à la clinique."
		return e, nil
	default:
		p, err = caisse.DemanderMobilePatient(ctx, db, d.PatientID, d.FactureID,
			caisse.NouveauMobile{Telephone: d.Telephone, Montant: d.Montant, Monnaie: d.Monnaie}, d.Reference)
		var saisieCaisse caisse.ErreurSaisie
		var saisiePaiement paiement.ErreurSaisie
		switch {
		case errors.As(err, &saisieCaisse), errors.As(err, &saisiePaiement):
			e.Statut, e.Motif = synchro.DemandeRefusee, err.Error()
			return e, nil
		case errors.Is(err, caisse.ErrIntrouvable):
			e.Statut, e.Motif = synchro.DemandeRefusee, "Facture introuvable à la clinique."
			return e, nil
		case err != nil:
			return e, err
		}
		var numero, facture string
		_ = db.QueryRow(`SELECT numero FROM patients WHERE id = ?`, d.PatientID).Scan(&numero)
		_ = db.QueryRow(`SELECT numero FROM factures WHERE id = ?`, d.FactureID).Scan(&facture)
		audit.Enregistrer(db, audit.Entree{Identifiant: "patient " + numero, Action: audit.DemandeMobile, Cible: facture,
			Details: fmt.Sprintf("%d %s demandés au %s (%s) depuis l'espace patient en ligne", p.Montant, p.Monnaie, p.Telephone,
				p.NomOperateur)})
	}
	e.Statut, e.Motif, e.Operateur = p.Statut, p.Motif, p.NomOperateur
	return e, nil
}

// ---------- Serveur en ligne ----------

// echangerDemandes reçoit du serveur d'une clinique l'état des demandes
// qu'il a prises et lui renvoie celles qui attendent.
func (s *Serveur) echangerDemandes(w http.ResponseWriter, r *http.Request) {
	if !s.EnLigne {
		erreur(w, http.StatusNotFound, "Adresse inconnue.")
		return
	}
	cle, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	ab, err := s.Plateforme.VerifierCle(cle)
	if errors.Is(err, plateforme.ErrCleRefusee) {
		erreur(w, http.StatusUnauthorized, "Clé de liaison refusée. Vérifiez-la dans l'espace administrateur de la clinique.")
		return
	}
	if err != nil {
		erreurInterne(w, err)
		return
	}
	var req synchro.EchangeDemandes
	if !lireJSON(w, r, &req) {
		return
	}
	if req.Clinique != ab.Code {
		erreur(w, http.StatusForbidden, "Cette clé de liaison n'est pas celle de cette clinique.")
		return
	}
	if ab.Suspendue {
		erreur(w, http.StatusForbidden, "L'accès à kassMedical+ est suspendu pour cette clinique.")
		return
	}
	if _, err := os.Stat(s.Cliniques.Chemin(ab.Code)); err != nil {
		// Cette clinique n'a encore rien envoyé : personne n'a pu payer.
		envoyer(w, synchro.ReponseDemandes{Demandes: []synchro.DemandeEnLigne{}})
		return
	}
	c, err := s.Cliniques.Copie(ab.Code)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	rep, err := synchro.EchangerDemandes(c.DB, req.Etats)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	envoyer(w, rep)
}
