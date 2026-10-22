package serveur

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"github.com/christiankass/kassmedical-plus/internal/audit"
	"github.com/christiankass/kassmedical-plus/internal/auth"
	"github.com/christiankass/kassmedical-plus/internal/roles"
)

// Mots de passe :
//   - chacun peut changer le sien en donnant l'actuel ;
//   - en cas d'oubli, l'administrateur kassMedical+ en donne un nouveau
//     à n'importe quel compte d'une clinique (le directeur le fait déjà
//     pour son personnel dans les paramètres).

type demandeChangement struct {
	Actuel  string `json:"actuel"`
	Nouveau string `json:"nouveau"`
}

// changerSonMotDePasse vérifie l'actuel puis le remplace. Elle renvoie
// faux après avoir répondu en cas d'erreur.
func changerSonMotDePasse(w http.ResponseWriter, db *sql.DB, u *auth.Utilisateur, req demandeChangement) bool {
	if _, err := auth.Authentifier(db, u.Identifiant, req.Actuel); err != nil {
		switch {
		case errors.Is(err, auth.ErrBloque):
			erreur(w, http.StatusTooManyRequests, "Trop d'essais incorrects : ce compte est bloqué pendant 5 minutes.")
		case errors.Is(err, auth.ErrIdentifiants):
			erreur(w, http.StatusBadRequest, "Le mot de passe actuel est incorrect.")
		default:
			erreurInterne(w, err)
		}
		return false
	}
	if err := auth.VerifierMotDePasse(req.Nouveau); err != nil {
		erreur(w, http.StatusBadRequest, majuscule(err.Error())+".")
		return false
	}
	if err := auth.ChangerMotDePasse(db, u.ID, req.Nouveau); err != nil {
		erreurInterne(w, err)
		return false
	}
	return true
}

// monMotDePasse : un membre du personnel change son propre mot de passe.
// Ses autres sessions sont fermées ; celle-ci est rouverte aussitôt.
func (s *Serveur) monMotDePasse(w http.ResponseWriter, r *http.Request) {
	var req demandeChangement
	if !lireJSON(w, r, &req) {
		return
	}
	se := sessionDe(r)
	if !changerSonMotDePasse(w, se.clinique.DB, se.utilisateur, req) {
		return
	}
	audit.Enregistrer(se.clinique.DB, audit.Entree{UtilisateurID: &se.utilisateur.ID, Identifiant: se.utilisateur.Identifiant,
		Action: audit.ChangementMotDePasse, Cible: "compte:" + itoa(se.utilisateur.ID), AdresseIP: ip(r)})
	jeton, err := auth.OuvrirSession(se.clinique.DB, se.utilisateur.ID)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: NomCookie, Value: se.clinique.Code + "." + jeton, Path: "/",
		HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode})
	w.WriteHeader(http.StatusNoContent)
}

// monMotDePasseAdmin : l'administrateur kassMedical+ change le sien.
func (s *Serveur) monMotDePasseAdmin(w http.ResponseWriter, r *http.Request) {
	var req demandeChangement
	if !lireJSON(w, r, &req) {
		return
	}
	u := adminDe(r)
	if !changerSonMotDePasse(w, s.Plateforme.DB, u, req) {
		return
	}
	audit.Enregistrer(s.Plateforme.DB, audit.Entree{UtilisateurID: &u.ID, Identifiant: u.Identifiant,
		Action: audit.ChangementMotDePasse, Cible: "compte:" + itoa(u.ID), AdresseIP: ip(r)})
	s.ouvrirSessionAdmin(w, r, u)
}

// cliniqueComptes ouvre la clinique du chemin pour l'administrateur. Les
// comptes ne se gèrent que sur le serveur de la clinique : le serveur en
// ligne n'en a qu'une copie.
func (s *Serveur) cliniqueComptes(w http.ResponseWriter, r *http.Request) (*sql.DB, string, bool) {
	if s.EnLigne {
		erreur(w, http.StatusBadRequest, "Les comptes se gèrent sur le serveur de la clinique, pas sur le serveur en ligne.")
		return nil, "", false
	}
	code := strings.ToLower(r.PathValue("code"))
	c, err := s.Cliniques.Ouvrir(code)
	if err != nil {
		erreur(w, http.StatusNotFound, "Cette clinique n'existe pas.")
		return nil, "", false
	}
	return c.DB, c.Code, true
}

// comptesAdmin liste les comptes d'une clinique : nom, identifiant, rôle,
// état. Aucune donnée de patient.
func (s *Serveur) comptesAdmin(w http.ResponseWriter, r *http.Request) {
	db, _, ok := s.cliniqueComptes(w, r)
	if !ok {
		return
	}
	comptes, err := auth.Comptes(db)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	type compte struct {
		auth.Compte
		LibelleRole string `json:"libelleRole"`
	}
	res := make([]compte, len(comptes))
	for i, c := range comptes {
		res[i] = compte{c, roles.Libelles[c.Role]}
	}
	envoyer(w, res)
}

// reinitialiserAdmin donne un nouveau mot de passe à un compte d'une
// clinique (mot de passe oublié). Le compte est débloqué et ses sessions
// fermées. C'est noté dans le journal de la clinique et de la plateforme.
func (s *Serveur) reinitialiserAdmin(w http.ResponseWriter, r *http.Request) {
	db, code, ok := s.cliniqueComptes(w, r)
	if !ok {
		return
	}
	id, ok := idChemin(w, r)
	if !ok || id == 0 {
		return
	}
	var req struct {
		MotDePasse string `json:"motDePasse"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	if err := auth.VerifierMotDePasse(req.MotDePasse); err != nil {
		erreur(w, http.StatusBadRequest, majuscule(err.Error())+".")
		return
	}
	err := auth.ChangerMotDePasse(db, id, req.MotDePasse)
	if errors.Is(err, sql.ErrNoRows) {
		erreur(w, http.StatusNotFound, "Ce compte n'existe pas.")
		return
	}
	if err != nil {
		erreurInterne(w, err)
		return
	}
	u := adminDe(r)
	audit.Enregistrer(db, audit.Entree{Identifiant: "kassMedical+ : " + u.Identifiant,
		Action: audit.ChangementMotDePasse, Cible: "compte:" + itoa(id), Details: "mot de passe oublié", AdresseIP: ip(r)})
	audit.Enregistrer(s.Plateforme.DB, audit.Entree{UtilisateurID: &u.ID, Identifiant: u.Identifiant,
		Action: audit.ChangementMotDePasse, Cible: "clinique:" + code + " compte:" + itoa(id), AdresseIP: ip(r)})
	w.WriteHeader(http.StatusNoContent)
}
