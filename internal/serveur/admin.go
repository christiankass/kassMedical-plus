package serveur

import (
	"context"
	"encoding/base64"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/audit"
	"github.com/christiankass/kassmedical-plus/internal/auth"
	"github.com/christiankass/kassmedical-plus/internal/clinique"
	"github.com/christiankass/kassmedical-plus/internal/parametres"
	"github.com/christiankass/kassmedical-plus/internal/pays"
	"github.com/christiankass/kassmedical-plus/internal/plateforme"
	"github.com/christiankass/kassmedical-plus/internal/roles"
)

// NomCookieAdmin est le cookie de session de l'administrateur kassMedical+.
// Il est distinct de celui des cliniques : une session de clinique ne
// donne jamais accès à l'espace administrateur, et inversement.
const NomCookieAdmin = "km_admin"

// L'espace administrateur ne montre que des informations sur les
// cliniques clientes (nom, pays, nombre de comptes), jamais de données
// de patients.

type cleAdmin struct{}

func adminDe(r *http.Request) *auth.Utilisateur {
	u, _ := r.Context().Value(cleAdmin{}).(*auth.Utilisateur)
	return u
}

// administrateur n'appelle suivant que pour une session administrateur valide.
func (s *Serveur) administrateur(suivant http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(NomCookieAdmin)
		if err != nil {
			erreur(w, http.StatusUnauthorized, "Veuillez vous connecter.")
			return
		}
		u, err := auth.Session(s.Plateforme.DB, cookie.Value)
		if errors.Is(err, auth.ErrSessionExpiree) {
			effacerCookieNomme(w, NomCookieAdmin)
			erreur(w, http.StatusUnauthorized, "Votre session a expiré après une période d'inactivité. Veuillez vous reconnecter.")
			return
		}
		if err != nil || u.Role != roles.Administrateur {
			if err != nil && !errors.Is(err, auth.ErrSession) {
				log.Printf("session administrateur : %v", err)
			}
			effacerCookieNomme(w, NomCookieAdmin)
			erreur(w, http.StatusUnauthorized, "Veuillez vous connecter.")
			return
		}
		suivant(w, r.WithContext(context.WithValue(r.Context(), cleAdmin{}, u)))
	}
}

func (s *Serveur) listePays(w http.ResponseWriter, r *http.Request) {
	envoyer(w, pays.Liste)
}

// installation crée le premier administrateur kassMedical+, sur
// présentation du code affiché dans la fenêtre du serveur.
func (s *Serveur) installation(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code        string `json:"code"`
		Identifiant string `json:"identifiant"`
		NomComplet  string `json:"nomComplet"`
		MotDePasse  string `json:"motDePasse"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	installee, err := s.Plateforme.Installee()
	if err != nil {
		erreurInterne(w, err)
		return
	}
	if installee {
		erreur(w, http.StatusConflict, "Le compte administrateur existe déjà. Connectez-vous.")
		return
	}
	if !s.sansCode(r) && !s.Plateforme.VerifierCode(strings.TrimSpace(req.Code)) {
		audit.Enregistrer(s.Plateforme.DB, audit.Entree{Identifiant: req.Identifiant, Action: audit.EchecConnexion,
			Details: "code d'installation incorrect", AdresseIP: ip(r)})
		erreur(w, http.StatusForbidden, "Code d'installation incorrect. Recopiez le code affiché dans la fenêtre noire de kassMedical+.")
		return
	}
	req.Identifiant = strings.TrimSpace(req.Identifiant)
	if msg := verifierCompte(req.Identifiant, req.NomComplet, req.MotDePasse); msg != "" {
		erreur(w, http.StatusBadRequest, msg)
		return
	}
	id, err := auth.CreerUtilisateur(s.Plateforme.DB, req.Identifiant, strings.TrimSpace(req.NomComplet),
		roles.Administrateur, req.MotDePasse)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	s.Plateforme.TerminerInstallation()
	audit.Enregistrer(s.Plateforme.DB, audit.Entree{UtilisateurID: &id, Identifiant: req.Identifiant,
		Action: audit.Installation, Details: "création du premier administrateur", AdresseIP: ip(r)})
	s.ouvrirSessionAdmin(w, r, &auth.Utilisateur{ID: id, Identifiant: req.Identifiant,
		NomComplet: strings.TrimSpace(req.NomComplet), Role: roles.Administrateur})
}

func (s *Serveur) connexionAdmin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Identifiant string `json:"identifiant"`
		MotDePasse  string `json:"motDePasse"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	req.Identifiant = strings.TrimSpace(req.Identifiant)
	u, err := auth.Authentifier(s.Plateforme.DB, req.Identifiant, req.MotDePasse)
	entree := audit.Entree{Identifiant: req.Identifiant, AdresseIP: ip(r)}
	if u != nil {
		entree.UtilisateurID = &u.ID
	}
	switch {
	case errors.Is(err, auth.ErrBloque):
		entree.Action = audit.CompteBloque
		audit.Enregistrer(s.Plateforme.DB, entree)
		erreur(w, http.StatusTooManyRequests, "Trop d'essais incorrects : ce compte est bloqué pendant 5 minutes.")
		return
	case errors.Is(err, auth.ErrIdentifiants):
		entree.Action = audit.EchecConnexion
		audit.Enregistrer(s.Plateforme.DB, entree)
		erreur(w, http.StatusUnauthorized, "Identifiant ou mot de passe incorrect.")
		return
	case err != nil:
		erreurInterne(w, err)
		return
	}
	// Mot de passe juste : il reste le code à 6 chiffres du téléphone.
	etape, err := s.Plateforme.OuvrirAttente(u, time.Now())
	if err != nil {
		erreurInterne(w, err)
		return
	}
	envoyer(w, map[string]any{"etape": etape})
}

// codeAdmin termine la connexion de l'administrateur avec le code à
// 6 chiffres de son appli (et, la première fois, enregistre l'appli).
func (s *Serveur) codeAdmin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Jeton string `json:"jeton"`
		Code  string `json:"code"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	id, err := s.Plateforme.VerifierAttente(req.Jeton, req.Code, time.Now())
	entree := audit.Entree{AdresseIP: ip(r)}
	var u *auth.Utilisateur
	if id != 0 {
		entree.UtilisateurID = &id
		if u, _ = auth.Lire(s.Plateforme.DB, id); u != nil {
			entree.Identifiant = u.Identifiant
		}
	}
	switch {
	case errors.Is(err, plateforme.ErrAttente):
		erreur(w, http.StatusUnauthorized, "Le délai pour taper le code est dépassé. Recommencez la connexion.")
		return
	case errors.Is(err, plateforme.ErrCodeBloque):
		entree.Action = audit.CompteBloque
		entree.Details = "trop de codes de vérification faux"
		audit.Enregistrer(s.Plateforme.DB, entree)
		erreur(w, http.StatusTooManyRequests, "Trop de codes faux : ce compte est bloqué pendant 15 minutes.")
		return
	case errors.Is(err, plateforme.ErrCode):
		entree.Action = audit.EchecConnexion
		entree.Details = "code de vérification faux"
		audit.Enregistrer(s.Plateforme.DB, entree)
		erreur(w, http.StatusUnauthorized, "Code incorrect. Tapez le code affiché en ce moment dans l'appli.")
		return
	case err != nil:
		erreurInterne(w, err)
		return
	case u == nil:
		erreur(w, http.StatusUnauthorized, "Veuillez vous connecter.")
		return
	}
	entree.Action = audit.Connexion
	audit.Enregistrer(s.Plateforme.DB, entree)
	s.ouvrirSessionAdmin(w, r, u)
}

func (s *Serveur) ouvrirSessionAdmin(w http.ResponseWriter, r *http.Request, u *auth.Utilisateur) {
	jeton, err := auth.OuvrirSession(s.Plateforme.DB, u.ID)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: NomCookieAdmin, Value: jeton, Path: "/",
		HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode})
	envoyer(w, map[string]any{"utilisateur": u})
}

func (s *Serveur) deconnexionAdmin(w http.ResponseWriter, r *http.Request) {
	u := adminDe(r)
	if c, err := r.Cookie(NomCookieAdmin); err == nil {
		auth.FermerSession(s.Plateforme.DB, c.Value)
	}
	audit.Enregistrer(s.Plateforme.DB, audit.Entree{UtilisateurID: &u.ID, Identifiant: u.Identifiant,
		Action: audit.Deconnexion, AdresseIP: ip(r)})
	effacerCookieNomme(w, NomCookieAdmin)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Serveur) moiAdmin(w http.ResponseWriter, r *http.Request) {
	envoyer(w, map[string]any{"utilisateur": adminDe(r)})
}

// FicheClinique est ce que l'administrateur voit d'une clinique cliente.
type FicheClinique struct {
	parametres.Coordonnees
	Comptes    int  `json:"comptes"` // comptes actifs
	Desactivee bool `json:"desactivee"`
}

func (s *Serveur) cliniquesAdmin(w http.ResponseWriter, r *http.Request) {
	codes, err := s.Cliniques.Codes()
	if err != nil {
		erreurInterne(w, err)
		return
	}
	fiches := []FicheClinique{}
	for _, code := range codes {
		c, err := s.Cliniques.Ouvrir(code)
		if err != nil {
			log.Printf("clinique %s : %v", code, err)
			continue
		}
		var f FicheClinique
		if f.Coordonnees, err = parametres.LireCoordonnees(c.DB); err != nil {
			log.Printf("clinique %s : %v", code, err)
			continue
		}
		c.DB.QueryRow(`SELECT count(*) FROM utilisateurs WHERE actif = 1`).Scan(&f.Comptes)
		f.Desactivee, _ = clinique.Desactivee(c.DB)
		fiches = append(fiches, f)
	}
	envoyer(w, fiches)
}

// creerClinique crée l'espace d'une nouvelle clinique et son premier
// compte directeur.
func (s *Serveur) creerClinique(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code      string `json:"code"`
		Nom       string `json:"nom"`
		Pays      string `json:"pays"`
		Logo      string `json:"logo"` // image en base64, facultative
		Directeur struct {
			Identifiant string `json:"identifiant"`
			NomComplet  string `json:"nomComplet"`
			MotDePasse  string `json:"motDePasse"`
		} `json:"directeur"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	if s.EnLigne {
		erreur(w, http.StatusBadRequest, "Sur le serveur en ligne, on crée un abonnement : la clinique elle-même se crée sur son serveur local.")
		return
	}
	admin := adminDe(r)
	req.Code = strings.ToLower(strings.TrimSpace(req.Code))
	req.Nom = strings.TrimSpace(req.Nom)
	req.Directeur.Identifiant = strings.TrimSpace(req.Directeur.Identifiant)

	// Tout est vérifié avant de créer le fichier de la clinique.
	if !clinique.CodeNouveauValide(req.Code) {
		erreur(w, http.StatusBadRequest, "Le code de la clinique doit faire de 4 à 12 caractères, avec des lettres et des chiffres, sans accent, espace ni tiret (par exemple BB2026).")
		return
	}
	if _, err := s.Cliniques.Ouvrir(req.Code); err == nil {
		erreur(w, http.StatusConflict, "Une clinique utilise déjà ce code. Choisissez-en un autre.")
		return
	}
	if req.Nom == "" {
		erreur(w, http.StatusBadRequest, "Le nom de la clinique est obligatoire.")
		return
	}
	if _, ok := pays.Trouver(req.Pays); !ok {
		erreur(w, http.StatusBadRequest, "Choisissez un pays dans la liste.")
		return
	}
	if msg := verifierCompte(req.Directeur.Identifiant, req.Directeur.NomComplet, req.Directeur.MotDePasse); msg != "" {
		erreur(w, http.StatusBadRequest, "Directeur : "+msg)
		return
	}
	var logo []byte
	if req.Logo != "" {
		var err error
		if logo, err = base64.StdEncoding.DecodeString(req.Logo); err != nil {
			erreur(w, http.StatusBadRequest, "Le logo n'a pas pu être lu. Choisissez à nouveau l'image.")
			return
		}
	}

	c, err := s.Cliniques.Creer(req.Code, req.Nom)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	echec := func(err error) {
		if errAnnul := s.Cliniques.Annuler(req.Code); errAnnul != nil {
			log.Printf("annulation de la clinique %s : %v", req.Code, errAnnul)
		}
		if msg, ok := messageSaisie(err); ok {
			erreur(w, http.StatusBadRequest, msg)
			return
		}
		erreurInterne(w, err)
	}
	if err := parametres.DefinirPays(c.DB, req.Pays); err != nil {
		echec(err)
		return
	}
	if err := parametres.DefinirLogo(c.DB, logo); err != nil {
		echec(err)
		return
	}
	if err := parametres.ModifierCoordonnees(c.DB, req.Nom, "", ""); err != nil {
		echec(err)
		return
	}
	idDirecteur, err := auth.CreerUtilisateur(c.DB, req.Directeur.Identifiant, strings.TrimSpace(req.Directeur.NomComplet),
		roles.Directeur, req.Directeur.MotDePasse)
	if err != nil {
		echec(err)
		return
	}
	auteur := "admin:" + admin.Identifiant
	audit.Enregistrer(c.DB, audit.Entree{Identifiant: auteur, Action: audit.CreationClinique, Cible: req.Code,
		Details: req.Nom, AdresseIP: ip(r)})
	audit.Enregistrer(c.DB, audit.Entree{Identifiant: auteur, Action: audit.CreationCompte,
		Cible: req.Directeur.Identifiant, Details: "rôle directeur", AdresseIP: ip(r)})
	audit.Enregistrer(s.Plateforme.DB, audit.Entree{UtilisateurID: &admin.ID, Identifiant: admin.Identifiant,
		Action: audit.CreationClinique, Cible: req.Code,
		Details: req.Nom + ", directeur " + req.Directeur.Identifiant + " (n° " + itoa(idDirecteur) + ")", AdresseIP: ip(r)})

	coord, err := parametres.LireCoordonnees(c.DB)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	w.WriteHeader(http.StatusCreated)
	envoyer(w, FicheClinique{Coordonnees: coord, Comptes: 1})
}

func (s *Serveur) journalAdmin(w http.ResponseWriter, r *http.Request) {
	entrees, err := audit.Derniers(s.Plateforme.DB, 500)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	envoyer(w, entrees)
}

// logo sert le logo d'une clinique. Il n'est pas secret : l'écran de
// connexion l'affiche avant toute connexion.
func (s *Serveur) logo(w http.ResponseWriter, r *http.Request) {
	c, err := s.Cliniques.Ouvrir(r.PathValue("code"))
	if err != nil {
		erreur(w, http.StatusNotFound, "Clinique inconnue.")
		return
	}
	image, t, err := parametres.Logo(c.DB)
	if err != nil {
		erreur(w, http.StatusNotFound, "Pas de logo.")
		return
	}
	w.Header().Set("Content-Type", t)
	w.Header().Set("Cache-Control", "no-cache")
	w.Write(image)
}

// activerClinique désactive ou réactive une clinique sur son serveur.
// Désactivée, plus personne ne peut s'y connecter ; ses données restent.
func (s *Serveur) activerClinique(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Desactivee bool `json:"desactivee"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	c, ok := s.cliniqueAdmin(w, r)
	if !ok {
		return
	}
	if err := clinique.Desactiver(c.DB, req.Desactivee); err != nil {
		erreurInterne(w, err)
		return
	}
	admin := adminDe(r)
	action := audit.ReactivationClinique
	if req.Desactivee {
		action = audit.DesactivationClinique
	}
	audit.Enregistrer(c.DB, audit.Entree{Identifiant: "admin:" + admin.Identifiant, Action: action, Cible: c.Code, AdresseIP: ip(r)})
	s.noterAdmin(r, action, c.Code, c.Nom)
	w.WriteHeader(http.StatusNoContent)
}

// supprimerClinique retire une clinique désactivée de la liste. Son
// fichier est rangé dans la corbeille, pas effacé.
func (s *Serveur) supprimerClinique(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Confirmation string `json:"confirmation"` // le code de la clinique, retapé
	}
	if !lireJSON(w, r, &req) {
		return
	}
	c, ok := s.cliniqueAdmin(w, r)
	if !ok {
		return
	}
	if desactivee, err := clinique.Desactivee(c.DB); err != nil || !desactivee {
		if err != nil {
			erreurInterne(w, err)
		} else {
			erreur(w, http.StatusBadRequest, "Désactivez d'abord la clinique, puis supprimez-la.")
		}
		return
	}
	if strings.ToLower(strings.TrimSpace(req.Confirmation)) != c.Code {
		erreur(w, http.StatusBadRequest, "Tapez le code de la clinique pour confirmer la suppression.")
		return
	}
	code, nom := c.Code, c.Nom
	fichier, err := s.Cliniques.Supprimer(code)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	s.noterAdmin(r, audit.SuppressionClinique, code, nom+", fichier rangé dans "+fichier)
	w.WriteHeader(http.StatusNoContent)
}

