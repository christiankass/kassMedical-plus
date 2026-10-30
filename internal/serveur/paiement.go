package serveur

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/christiankass/kassmedical-plus/internal/audit"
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
