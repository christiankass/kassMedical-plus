package serveur

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/audit"
	"github.com/christiankass/kassmedical-plus/internal/caisse"
	"github.com/christiankass/kassmedical-plus/internal/paiement"
	"github.com/christiankass/kassmedical-plus/internal/parametres"
)

// Paramètres > Paiement mobile (V2, étape 1) : le compte marchand de la
// clinique chez pawaPay et le paiement d'essai. Réservé au directeur, et
// seulement sur le serveur de la clinique : le jeton n'est jamais recopié
// sur le serveur en ligne.

func (s *Serveur) surLeServeurDeLaClinique(w http.ResponseWriter) bool {
	if s.EnLigne {
		erreur(w, http.StatusForbidden, "Le paiement mobile se règle sur le serveur de la clinique.")
		return false
	}
	return true
}

func (s *Serveur) resultatPaiement(w http.ResponseWriter, err error) bool {
	var e paiement.ErreurSaisie
	switch {
	case err == nil:
		return true
	case errors.As(err, &e):
		erreur(w, http.StatusBadRequest, string(e))
		return false
	case errors.Is(err, paiement.ErrIntrouvable):
		erreur(w, http.StatusNotFound, "Ce paiement n'existe pas.")
		return false
	}
	erreurInterne(w, err)
	return false
}

// comptePaiement renvoie le compte (sans le jeton), les monnaies de la
// clinique et les derniers paiements d'essai.
func (s *Serveur) comptePaiement(w http.ResponseWriter, r *http.Request) {
	if !s.surLeServeurDeLaClinique(w) {
		return
	}
	db := sessionDe(r).clinique.DB
	c, err := paiement.LireCompte(db)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	coord, err := parametres.LireCoordonnees(db)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	essais, err := paiement.Essais(db, 10)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	monnaies := []string{coord.Monnaie}
	if coord.MonnaieSecondaire != "" {
		monnaies = append(monnaies, coord.MonnaieSecondaire)
	}
	envoyer(w, map[string]any{"compte": c, "monnaies": monnaies, "pays": coord.NomPays, "essais": essais})
}

func (s *Serveur) enregistrerComptePaiement(w http.ResponseWriter, r *http.Request) {
	if !s.surLeServeurDeLaClinique(w) {
		return
	}
	var req struct {
		Mode  string `json:"mode"`
		Jeton string `json:"jeton"` // vide : garder celui déjà enregistré
	}
	if !lireJSON(w, r, &req) {
		return
	}
	se := sessionDe(r)
	c, err := paiement.Enregistrer(r.Context(), se.clinique.DB, req.Mode, req.Jeton, se.utilisateur.Identifiant)
	if !s.resultatPaiement(w, err) {
		return
	}
	detail := "compte pawaPay vérifié (essai)"
	if c.Mode == paiement.ModeReel {
		detail = "compte pawaPay vérifié (vrai compte)"
	}
	if req.Jeton != "" {
		detail += ", nouveau jeton …" + c.JetonFin
	}
	s.tracer(r, "paiement mobile", detail)
	envoyer(w, c)
}

func (s *Serveur) retirerComptePaiement(w http.ResponseWriter, r *http.Request) {
	if !s.surLeServeurDeLaClinique(w) {
		return
	}
	if !s.resultatPaiement(w, paiement.Retirer(sessionDe(r).clinique.DB)) {
		return
	}
	s.tracer(r, "paiement mobile", "compte pawaPay retiré")
	w.WriteHeader(http.StatusNoContent)
}

// ouvrirPaiementPatient permet (ou non) aux patients de payer leurs
// factures depuis leur espace patient (V2, étape 3).
func (s *Serveur) ouvrirPaiementPatient(w http.ResponseWriter, r *http.Request) {
	if !s.surLeServeurDeLaClinique(w) {
		return
	}
	var req struct {
		Actif bool `json:"actif"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	db := sessionDe(r).clinique.DB
	if !s.resultatPaiement(w, paiement.OuvrirEspacePatient(db, req.Actif)) {
		return
	}
	detail := "paiement depuis l'espace patient fermé"
	if req.Actif {
		detail = "paiement depuis l'espace patient ouvert"
	}
	s.tracer(r, "paiement mobile", detail)
	c, err := paiement.LireCompte(db)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	envoyer(w, c)
}

func (s *Serveur) paiementDEssai(w http.ResponseWriter, r *http.Request) {
	if !s.surLeServeurDeLaClinique(w) {
		return
	}
	var req struct {
		Telephone string `json:"telephone"`
		Montant   int64  `json:"montant"`
		Monnaie   string `json:"monnaie"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	se := sessionDe(r)
	p, err := paiement.Essayer(r.Context(), se.clinique.DB, req.Telephone, req.Montant, req.Monnaie, se.utilisateur.Identifiant)
	if !s.resultatPaiement(w, err) {
		return
	}
	audit.Enregistrer(se.clinique.DB, audit.Entree{UtilisateurID: &se.utilisateur.ID, Identifiant: se.utilisateur.Identifiant,
		Action: audit.PaiementEssai, Cible: p.Telephone,
		Details: strconv.FormatInt(p.Montant, 10) + " " + p.Monnaie + " par " + p.NomOperateur, AdresseIP: ip(r)})
	envoyer(w, p)
}

// suivrePaiementDEssai redemande au prestataire où en est le paiement.
func (s *Serveur) suivrePaiementDEssai(w http.ResponseWriter, r *http.Request) {
	if !s.surLeServeurDeLaClinique(w) {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		erreur(w, http.StatusNotFound, "Ce paiement n'existe pas.")
		return
	}
	p, err := paiement.Actualiser(r.Context(), sessionDe(r).clinique.DB, id)
	if !s.resultatPaiement(w, err) {
		return
	}
	envoyer(w, p)
}

// ---------- Mobile Money à la caisse (V2, étape 2) ----------

// IntervalleMobile est le temps entre deux suivis des demandes Mobile
// Money en attente, quand plus personne ne regarde l'écran.
const IntervalleMobile = 20 * time.Second

// SuivreMobileEnBoucle suit les demandes en attente de toutes les
// cliniques : une facture passe en « payée » même si le caissier a
// quitté l'écran.
func (s *Serveur) SuivreMobileEnBoucle(ctx context.Context) {
	for {
		codes, err := s.Cliniques.Codes()
		if err == nil {
			for _, code := range codes {
				c, err := s.Cliniques.Ouvrir(code)
				if err != nil {
					continue
				}
				if err := caisse.SuivreTout(ctx, c.DB); err != nil && !errors.Is(err, context.Canceled) {
					log.Printf("Mobile Money de %s : %v", code, err)
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(IntervalleMobile):
		}
	}
}

func (s *Serveur) demanderMobile(w http.ResponseWriter, r *http.Request) {
	if !s.surLeServeurDeLaClinique(w) {
		return
	}
	id, ok := idChemin(w, r)
	if !ok {
		return
	}
	var req caisse.NouveauMobile
	if !lireJSON(w, r, &req) {
		return
	}
	db := sessionDe(r).clinique.DB
	p, err := caisse.DemanderMobile(r.Context(), db, id, req, auteurCaisse(r))
	if !s.resultatMobile(w, err) {
		return
	}
	numero := "facture:" + itoa(id)
	if f, err := caisse.Lire(db, id); err == nil {
		numero = f.Numero
	}
	s.tracerCaisse(r, audit.DemandeMobile, numero,
		fmt.Sprintf("%d %s demandés au %s (%s)", p.Montant, p.Monnaie, p.Telephone, p.NomOperateur))
	envoyerStatut(w, http.StatusCreated, p)
}

// suivreMobile redemande où en est une demande ; la facture est renvoyée
// avec, pour montrer le reçu dès que le patient a payé.
func (s *Serveur) suivreMobile(w http.ResponseWriter, r *http.Request) {
	if !s.surLeServeurDeLaClinique(w) {
		return
	}
	id, ok := idChemin(w, r)
	if !ok {
		return
	}
	db := sessionDe(r).clinique.DB
	p, err := caisse.SuivreMobile(r.Context(), db, id)
	if !s.resultatMobile(w, err) {
		return
	}
	if p.FactureID == 0 {
		erreur(w, http.StatusNotFound, "Ce paiement n'existe pas.")
		return
	}
	f, err := caisse.Lire(db, p.FactureID)
	if !s.resultatCaisse(w, err) {
		return
	}
	envoyer(w, map[string]any{"mobile": p, "facture": f})
}

func (s *Serveur) resultatMobile(w http.ResponseWriter, err error) bool {
	var e caisse.ErreurSaisie
	if errors.As(err, &e) {
		erreur(w, http.StatusBadRequest, string(e))
		return false
	}
	if errors.Is(err, caisse.ErrIntrouvable) {
		erreur(w, http.StatusNotFound, "Cet élément n'existe pas.")
		return false
	}
	return s.resultatPaiement(w, err)
}
