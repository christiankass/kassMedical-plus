package serveur

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/christiankass/kassmedical-plus/internal/audit"
	"github.com/christiankass/kassmedical-plus/internal/plateforme"
)

// Groupes de cliniques (multi-sites, étape 1) : l'administrateur crée un
// groupe, fixe son prix et y range les sites. Rien ne change encore dans
// les cliniques elles-mêmes.

type demandeGroupe struct {
	Nom    string `json:"nom"`
	Prix   int64  `json:"prix"`
	Devise string `json:"devise"`
}

// lireGroupe lit et contrôle le formulaire d'un groupe.
func lireGroupe(w http.ResponseWriter, r *http.Request) (demandeGroupe, bool) {
	var req demandeGroupe
	if !lireJSON(w, r, &req) {
		return req, false
	}
	req.Nom = strings.TrimSpace(req.Nom)
	req.Devise = strings.ToUpper(strings.TrimSpace(req.Devise))
	switch {
	case req.Nom == "":
		erreur(w, http.StatusBadRequest, "Le nom du groupe est obligatoire.")
	case req.Prix < 0:
		erreur(w, http.StatusBadRequest, "Le prix ne peut pas être négatif.")
	case !plateforme.DeviseValide(req.Devise):
		erreur(w, http.StatusBadRequest, "Devise inconnue : choisissez "+strings.Join(plateforme.Devises, ", ")+".")
	default:
		return req, true
	}
	return req, false
}

func idGroupe(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		erreur(w, http.StatusNotFound, "Groupe inconnu.")
		return 0, false
	}
	return id, true
}

// erreurGroupe répond aux erreurs connues des groupes.
func erreurGroupe(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, plateforme.ErrGroupe):
		erreur(w, http.StatusNotFound, "Groupe inconnu.")
	case errors.Is(err, plateforme.ErrNomGroupe):
		erreur(w, http.StatusConflict, "Un groupe porte déjà ce nom.")
	case errors.Is(err, plateforme.ErrAbonnement):
		erreur(w, http.StatusNotFound, "Abonnement inconnu.")
	default:
		erreurInterne(w, err)
	}
}

func (s *Serveur) noterAdmin(r *http.Request, action, cible, details string) {
	u := adminDe(r)
	audit.Enregistrer(s.Plateforme.DB, audit.Entree{UtilisateurID: &u.ID, Identifiant: u.Identifiant,
		Action: action, Cible: cible, Details: details, AdresseIP: ip(r)})
}

func (s *Serveur) groupes(w http.ResponseWriter, r *http.Request) {
	if !s.enLigneSeulement(w) {
		return
	}
	l, err := s.Plateforme.Groupes()
	if err != nil {
		erreurInterne(w, err)
		return
	}
	envoyer(w, l)
}

func (s *Serveur) creerGroupe(w http.ResponseWriter, r *http.Request) {
	if !s.enLigneSeulement(w) {
		return
	}
	req, ok := lireGroupe(w, r)
	if !ok {
		return
	}
	id, err := s.Plateforme.CreerGroupe(req.Nom, req.Prix, req.Devise)
	if err != nil {
		erreurGroupe(w, err)
		return
	}
	s.noterAdmin(r, audit.CreationGroupe, req.Nom, fmt.Sprintf("%d %s", req.Prix, req.Devise))
	g, _ := s.Plateforme.LireGroupe(id)
	w.WriteHeader(http.StatusCreated)
	envoyer(w, g)
}

func (s *Serveur) modifierGroupe(w http.ResponseWriter, r *http.Request) {
	if !s.enLigneSeulement(w) {
		return
	}
	id, ok := idGroupe(w, r)
	if !ok {
		return
	}
	req, ok := lireGroupe(w, r)
	if !ok {
		return
	}
	if err := s.Plateforme.ModifierGroupe(id, req.Nom, req.Prix, req.Devise); err != nil {
		erreurGroupe(w, err)
		return
	}
	s.noterAdmin(r, audit.ModificationGroupe, req.Nom, fmt.Sprintf("%d %s", req.Prix, req.Devise))
	g, _ := s.Plateforme.LireGroupe(id)
	envoyer(w, g)
}

func (s *Serveur) supprimerGroupe(w http.ResponseWriter, r *http.Request) {
	if !s.enLigneSeulement(w) {
		return
	}
	id, ok := idGroupe(w, r)
	if !ok {
		return
	}
	g, err := s.Plateforme.LireGroupe(id)
	if err == nil {
		err = s.Plateforme.SupprimerGroupe(id)
	}
	if err != nil {
		erreurGroupe(w, err)
		return
	}
	s.noterAdmin(r, audit.SuppressionGroupe, g.Nom, strings.Join(g.Sites, ", "))
	w.WriteHeader(http.StatusNoContent)
}

func (s *Serveur) rangerSite(w http.ResponseWriter, r *http.Request) {
	if !s.enLigneSeulement(w) {
		return
	}
	var req struct {
		Groupe *int64 `json:"groupe"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	code := r.PathValue("code")
	if err := s.Plateforme.RangerSite(code, req.Groupe); err != nil {
		erreurGroupe(w, err)
		return
	}
	details := "hors groupe"
	if req.Groupe != nil {
		g, _ := s.Plateforme.LireGroupe(*req.Groupe)
		details = g.Nom
	}
	s.noterAdmin(r, audit.RangementSite, code, details)
	a, _ := s.Plateforme.LireAbonnement(code)
	envoyer(w, FicheAbonnement{Abonnement: a, Utilisation: s.utilisation(code)})
}

// suspendreGroupe suspend (ou réactive) tous les sites d'un groupe d'un
// coup : le prix du groupe se paie pour tous.
func (s *Serveur) suspendreGroupe(w http.ResponseWriter, r *http.Request) {
	if !s.enLigneSeulement(w) {
		return
	}
	id, ok := idGroupe(w, r)
	if !ok {
		return
	}
	var req struct {
		Suspendue bool   `json:"suspendue"`
		Motif     string `json:"motif"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	req.Motif = strings.TrimSpace(req.Motif)
	if req.Suspendue && req.Motif == "" {
		erreur(w, http.StatusBadRequest, "Indiquez le motif de la suspension : il sera affiché dans chaque site.")
		return
	}
	g, err := s.Plateforme.LireGroupe(id)
	if err != nil {
		erreurGroupe(w, err)
		return
	}
	action := audit.ReactivationClinique
	if req.Suspendue {
		action = audit.SuspensionClinique
	}
	for _, code := range g.Sites {
		if err := s.Plateforme.Suspendre(code, req.Suspendue, req.Motif); err != nil {
			erreurInterne(w, err)
			return
		}
		s.noterAdmin(r, action, code, req.Motif)
	}
	w.WriteHeader(http.StatusNoContent)
}
