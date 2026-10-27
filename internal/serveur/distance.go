package serveur

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/audit"
	"github.com/christiankass/kassmedical-plus/internal/auth"
	"github.com/christiankass/kassmedical-plus/internal/clinique"
	"github.com/christiankass/kassmedical-plus/internal/parametres"
	"github.com/christiankass/kassmedical-plus/internal/plateforme"
	"github.com/christiankass/kassmedical-plus/internal/roles"
)

// Accès du directeur à distance, sur le serveur en ligne. Le serveur en
// ligne ne garde qu'une copie des données, réécrite à chaque envoi de la
// clinique : le directeur peut la consulter, sans rien y modifier.
//
// Conditions : la clinique l'a autorisé dans ses Paramètres, le compte
// est celui du directeur, et il tape le code de son téléphone après son
// mot de passe. Les essais faux et le téléphone sont gardés dans la base
// de kassMedical+, pas dans la copie de la clinique.

// noter inscrit e au journal d'audit de la clinique. Sur le serveur en
// ligne, la copie de la clinique ne reçoit rien : l'événement va dans le
// journal de kassMedical+, avec le code de la clinique.
func (s *Serveur) noter(c *clinique.Clinique, e audit.Entree) {
	if !s.EnLigne {
		audit.Enregistrer(c.DB, e)
		return
	}
	e.UtilisateurID = nil
	e.Identifiant = e.Identifiant + " (" + c.Code + ")"
	e.Details = strings.TrimSpace("accès à distance " + e.Details)
	audit.Enregistrer(s.Plateforme.DB, e)
}

// accesDistanceOuvert dit si la clinique est abonnée, non suspendue, et a
// autorisé l'accès à distance. Sinon, il répond lui-même.
func (s *Serveur) accesDistanceOuvert(w http.ResponseWriter, c *clinique.Clinique) bool {
	a, err := s.Plateforme.LireAbonnement(c.Code)
	if err != nil {
		erreur(w, http.StatusUnauthorized, "Code clinique, identifiant ou mot de passe incorrect.")
		return false
	}
	if a.Suspendue {
		erreur(w, http.StatusForbidden, "L'accès à kassMedical+ est suspendu pour cette clinique. Contactez kassMedical+.")
		return false
	}
	coord, err := parametres.LireCoordonnees(c.DB)
	if err != nil {
		erreurInterne(w, err)
		return false
	}
	if !coord.AccesDistance {
		erreur(w, http.StatusForbidden, "L'accès à distance n'est pas ouvert pour cette clinique. "+
			"Le directeur l'autorise dans Paramètres, sur le serveur de la clinique.")
		return false
	}
	return true
}

// distanceFermee contrôle chaque requête d'une session à distance : seul
// le directeur, et seulement pour lire (la déconnexion mise à part).
func (s *Serveur) distanceFermee(w http.ResponseWriter, r *http.Request, c *clinique.Clinique, u *auth.Utilisateur) bool {
	if !s.accesDistanceOuvert(w, c) {
		return true
	}
	if u.Role != roles.Directeur {
		erreur(w, http.StatusForbidden, "Depuis internet, seul le directeur peut se connecter.")
		return true
	}
	if r.Method != http.MethodGet && r.URL.Path != "/api/deconnexion" {
		erreur(w, http.StatusForbidden, "Depuis internet, les données sont en lecture seule. "+
			"Pour modifier quelque chose, travaillez sur le serveur de la clinique.")
		return true
	}
	return false
}

// connexionDistance vérifie le mot de passe du directeur, puis demande le
// code de son téléphone (étape suivante : codeDistance).
func (s *Serveur) connexionDistance(w http.ResponseWriter, r *http.Request, c *clinique.Clinique, identifiant, mdp string) {
	if !s.accesDistanceOuvert(w, c) {
		return
	}
	maintenant := time.Now()
	entree := audit.Entree{Identifiant: identifiant, AdresseIP: ip(r)}
	u, err := auth.Verifier(c.DB, identifiant, mdp)
	if u != nil {
		bloque, errB := s.Plateforme.Bloque(c.Code, u.ID, maintenant)
		if errB != nil {
			erreurInterne(w, errB)
			return
		}
		if bloque {
			entree.Action = audit.CompteBloque
			s.noter(c, entree)
			erreur(w, http.StatusTooManyRequests, "Trop d'essais incorrects : ce compte est bloqué pendant 15 minutes.")
			return
		}
	}
	switch {
	case errors.Is(err, auth.ErrIdentifiants):
		entree.Action = audit.EchecConnexion
		if u != nil {
			bloque, errB := s.Plateforme.NoterEchec(c.Code, u.ID, maintenant)
			if errB != nil {
				erreurInterne(w, errB)
				return
			}
			if bloque {
				entree.Action = audit.CompteBloque
				s.noter(c, entree)
				erreur(w, http.StatusTooManyRequests, "Trop d'essais incorrects : ce compte est bloqué pendant 15 minutes.")
				return
			}
		}
		s.noter(c, entree)
		erreur(w, http.StatusUnauthorized, "Code clinique, identifiant ou mot de passe incorrect.")
		return
	case err != nil:
		erreurInterne(w, err)
		return
	}
	if u.Role != roles.Directeur {
		entree.Action = audit.AccesRefuse
		entree.Details = "seul le directeur se connecte depuis internet"
		s.noter(c, entree)
		erreur(w, http.StatusForbidden, "Depuis internet, seul le directeur peut se connecter. "+
			"Le reste du personnel travaille sur le serveur de la clinique.")
		return
	}
	etape, err := s.Plateforme.OuvrirAttenteDistance(c.Code, u, maintenant)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	envoyer(w, map[string]any{"etape": etape})
}

// codeDistance termine la connexion à distance avec le code à 6 chiffres
// du téléphone (et, la première fois, enregistre le téléphone).
func (s *Serveur) codeDistance(w http.ResponseWriter, r *http.Request) {
	if !s.EnLigne {
		erreur(w, http.StatusNotFound, "Cette page n'existe pas.")
		return
	}
	var req struct {
		Jeton string `json:"jeton"`
		Code  string `json:"code"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	code, id, err := s.Plateforme.VerifierAttenteDistance(req.Jeton, req.Code, time.Now())
	if errors.Is(err, plateforme.ErrAttente) {
		erreur(w, http.StatusUnauthorized, "Le délai pour taper le code est dépassé. Recommencez la connexion.")
		return
	}
	c, errC := s.Cliniques.Ouvrir(code)
	if errC != nil {
		erreur(w, http.StatusUnauthorized, "Veuillez vous connecter.")
		return
	}
	u, errU := auth.Lire(c.DB, id)
	if errU != nil {
		erreur(w, http.StatusUnauthorized, "Veuillez vous connecter.")
		return
	}
	entree := audit.Entree{Identifiant: u.Identifiant, AdresseIP: ip(r)}
	switch {
	case errors.Is(err, plateforme.ErrCodeBloque):
		entree.Action = audit.CompteBloque
		entree.Details = "trop de codes de vérification faux"
		s.noter(c, entree)
		erreur(w, http.StatusTooManyRequests, "Trop de codes faux : ce compte est bloqué pendant 15 minutes.")
		return
	case errors.Is(err, plateforme.ErrCode):
		entree.Action = audit.EchecConnexion
		entree.Details = "code de vérification faux"
		s.noter(c, entree)
		erreur(w, http.StatusUnauthorized, "Code incorrect. Tapez le code affiché en ce moment dans l'appli.")
		return
	case err != nil:
		erreurInterne(w, err)
		return
	}
	// Tout est revérifié : l'accès a pu être fermé pendant la saisie du code.
	if !s.accesDistanceOuvert(w, c) {
		return
	}
	if u.Role != roles.Directeur {
		erreur(w, http.StatusForbidden, "Depuis internet, seul le directeur peut se connecter.")
		return
	}
	// La session vit dans la table sessions de la copie, qui n'est jamais
	// envoyée ni réécrite par la synchronisation.
	jeton, err := auth.OuvrirSession(c.DB, u.ID)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	entree.Action = audit.Connexion
	s.noter(c, entree)
	s.ouvrirSession(w, r, c, u, jeton)
}

// modifierAccesDistance ouvre ou ferme l'accès du directeur depuis
// internet. Le choix part vers le serveur en ligne au prochain envoi.
func (s *Serveur) modifierAccesDistance(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Autorise bool `json:"autorise"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	if !s.resultat(w, parametres.DefinirAccesDistance(sessionDe(r).clinique.DB, req.Autorise)) {
		return
	}
	if req.Autorise {
		s.tracer(r, "acces-distance", "accès du directeur depuis internet autorisé")
	} else {
		s.tracer(r, "acces-distance", "accès du directeur depuis internet fermé")
	}
	w.WriteHeader(http.StatusNoContent)
}
