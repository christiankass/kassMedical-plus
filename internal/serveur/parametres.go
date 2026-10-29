package serveur

import (
	"database/sql"
	"encoding/base64"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/christiankass/kassmedical-plus/internal/audit"
	"github.com/christiankass/kassmedical-plus/internal/auth"
	"github.com/christiankass/kassmedical-plus/internal/parametres"
	"github.com/christiankass/kassmedical-plus/internal/roles"
	"github.com/christiankass/kassmedical-plus/internal/synchro"
)

// Les adresses /api/parametres/... sont réservées au module « parametres »
// (le directeur). Chaque modification est inscrite au journal d'audit.

// RolePropose est un rôle que le directeur peut donner à un compte.
type RolePropose struct {
	ID      roles.Role `json:"id"`
	Libelle string     `json:"libelle"`
}

func (s *Serveur) lireParametres(w http.ResponseWriter, r *http.Request) {
	db := sessionDe(r).clinique.DB
	tout, err := parametres.Lire(db)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	comptes, err := auth.Comptes(db)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	var rolesProposes []RolePropose
	for _, ro := range roles.Personnel {
		rolesProposes = append(rolesProposes, RolePropose{ro, roles.Libelles[ro]})
	}
	envoyer(w, map[string]any{
		"parametres": tout,
		"personnel":  comptes,
		"roles":      rolesProposes,
	})
}

func (s *Serveur) modifierCoordonnees(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Nom       string `json:"nom"`
		Adresse   string `json:"adresse"`
		Telephone string `json:"telephone"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	if !s.resultat(w, parametres.ModifierCoordonnees(sessionDe(r).clinique.DB, req.Nom, req.Adresse, req.Telephone)) {
		return
	}
	s.tracer(r, "clinique", "coordonnées")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Serveur) modifierRemiseMax(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RemiseMax int `json:"remiseMax"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	if !s.resultat(w, parametres.DefinirRemiseMax(sessionDe(r).clinique.DB, req.RemiseMax)) {
		return
	}
	s.tracer(r, "caisse", "remise maximale du caissier : "+itoa(int64(req.RemiseMax))+" %")
	w.WriteHeader(http.StatusNoContent)
}

// modifierMarqueSite fixe la marque placée devant les nouveaux numéros
// de dossiers, d'examens et de séjours.
func (s *Serveur) modifierMarqueSite(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Marque string `json:"marque"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	db := sessionDe(r).clinique.DB
	if !s.resultat(w, parametres.DefinirMarqueSite(db, req.Marque)) {
		return
	}
	marque, _ := parametres.MarqueSite(db)
	if marque == "" {
		s.tracer(r, "clinique", "marque du site retirée")
	} else {
		s.tracer(r, "clinique", "marque du site : "+marque)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Serveur) modifierLogo(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Image string `json:"image"` // base64 ; vide pour retirer le logo
	}
	if !lireJSON(w, r, &req) {
		return
	}
	image, err := base64.StdEncoding.DecodeString(req.Image)
	if err != nil {
		erreur(w, http.StatusBadRequest, "Le logo n'a pas pu être lu. Choisissez à nouveau l'image.")
		return
	}
	if !s.resultat(w, parametres.DefinirLogo(sessionDe(r).clinique.DB, image)) {
		return
	}
	detail := "nouveau logo"
	if len(image) == 0 {
		detail = "logo retiré"
	}
	s.tracer(r, "logo", detail)
	w.WriteHeader(http.StatusNoContent)
}

// enregistrerListe crée (POST) ou modifie (PUT .../{id}) une ligne d'une
// des listes de paramétrage.
func (s *Serveur) enregistrerListe(w http.ResponseWriter, r *http.Request) {
	id, ok := idChemin(w, r)
	if !ok {
		return
	}
	db := sessionDe(r).clinique.DB
	liste := r.PathValue("liste")
	var (
		nouvelID int64
		nom      string
		err      error
	)
	switch liste {
	case "services":
		var v parametres.Service
		if !lireJSON(w, r, &v) {
			return
		}
		v.ID, nom = id, v.Nom
		nouvelID, err = parametres.EnregistrerService(db, v)
	case "salles":
		var v parametres.Salle
		if !lireJSON(w, r, &v) {
			return
		}
		v.ID, nom = id, v.Nom
		nouvelID, err = parametres.EnregistrerSalle(db, v)
	case "types-consultation":
		var v parametres.TypeConsultation
		if !lireJSON(w, r, &v) {
			return
		}
		v.ID, nom = id, v.Nom
		nouvelID, err = parametres.EnregistrerTypeConsultation(db, v)
	case "organismes":
		var v parametres.Organisme
		if !lireJSON(w, r, &v) {
			return
		}
		v.ID, nom = id, v.Nom
		nouvelID, err = parametres.EnregistrerOrganisme(db, v)
	case "actes":
		var v parametres.Acte
		if !lireJSON(w, r, &v) {
			return
		}
		v.ID, nom = id, v.Nom
		nouvelID, err = parametres.EnregistrerActe(db, v)
	case "lits":
		var v parametres.Lit
		if !lireJSON(w, r, &v) {
			return
		}
		v.ID, nom = id, v.Nom
		nouvelID, err = parametres.EnregistrerLit(db, v)
	default:
		erreur(w, http.StatusNotFound, "Adresse inconnue.")
		return
	}
	if !s.resultat(w, err) {
		return
	}
	action := "ajout"
	if id != 0 {
		action = "modification"
	}
	s.tracer(r, liste+":"+itoa(nouvelID), action+" : "+nom)
	if id == 0 {
		w.WriteHeader(http.StatusCreated)
	}
	envoyer(w, map[string]int64{"id": nouvelID})
}

func (s *Serveur) creerCompte(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Identifiant string     `json:"identifiant"`
		NomComplet  string     `json:"nomComplet"`
		Role        roles.Role `json:"role"`
		MotDePasse  string     `json:"motDePasse"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	req.Identifiant = strings.TrimSpace(req.Identifiant)
	if !roles.EstPersonnel(req.Role) {
		erreur(w, http.StatusBadRequest, "Choisissez un rôle dans la liste.")
		return
	}
	if msg := verifierCompte(req.Identifiant, req.NomComplet, req.MotDePasse); msg != "" {
		erreur(w, http.StatusBadRequest, msg)
		return
	}
	se := sessionDe(r)
	id, err := auth.CreerUtilisateur(se.clinique.DB, req.Identifiant, strings.TrimSpace(req.NomComplet), req.Role, req.MotDePasse)
	if err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed") {
		erreur(w, http.StatusConflict, "Cet identifiant est déjà utilisé dans votre clinique.")
		return
	}
	if err != nil {
		erreurInterne(w, err)
		return
	}
	audit.Enregistrer(se.clinique.DB, audit.Entree{UtilisateurID: &se.utilisateur.ID, Identifiant: se.utilisateur.Identifiant,
		Action: audit.CreationCompte, Cible: req.Identifiant, Details: "rôle " + string(req.Role), AdresseIP: ip(r)})
	w.WriteHeader(http.StatusCreated)
	envoyer(w, map[string]int64{"id": id})
}

func (s *Serveur) modifierCompte(w http.ResponseWriter, r *http.Request) {
	id, ok := idChemin(w, r)
	if !ok || id == 0 {
		return
	}
	var req struct {
		NomComplet string     `json:"nomComplet"`
		Role       roles.Role `json:"role"`
		Actif      bool       `json:"actif"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	se := sessionDe(r)
	if !roles.EstPersonnel(req.Role) {
		erreur(w, http.StatusBadRequest, "Choisissez un rôle dans la liste.")
		return
	}
	nom := strings.TrimSpace(req.NomComplet)
	if nom == "" || utf8.RuneCountInString(nom) > 100 {
		erreur(w, http.StatusBadRequest, "Le nom complet est obligatoire (100 caractères au maximum).")
		return
	}
	// Le directeur ne peut pas se retirer à lui-même ses droits : la
	// clinique pourrait se retrouver sans personne pour la gérer.
	if id == se.utilisateur.ID && (!req.Actif || req.Role != roles.Directeur) {
		erreur(w, http.StatusBadRequest, "Vous ne pouvez pas désactiver votre propre compte ni changer votre propre rôle.")
		return
	}
	err := auth.ModifierCompte(se.clinique.DB, id, nom, req.Role, req.Actif)
	if errors.Is(err, sql.ErrNoRows) {
		erreur(w, http.StatusNotFound, "Ce compte n'existe pas.")
		return
	}
	if err != nil {
		erreurInterne(w, err)
		return
	}
	etat := "actif"
	if !req.Actif {
		etat = "désactivé"
	}
	audit.Enregistrer(se.clinique.DB, audit.Entree{UtilisateurID: &se.utilisateur.ID, Identifiant: se.utilisateur.Identifiant,
		Action: audit.ModificationCompte, Cible: "compte:" + itoa(id),
		Details: nom + ", rôle " + string(req.Role) + ", " + etat, AdresseIP: ip(r)})
	w.WriteHeader(http.StatusNoContent)
}

// ---------- Outils ----------

// resultat traduit l'erreur d'une fonction de paramétrage en réponse HTTP.
// Il renvoie vrai s'il n'y a pas eu d'erreur.
func (s *Serveur) resultat(w http.ResponseWriter, err error) bool {
	if err == nil {
		return true
	}
	if msg, ok := messageSaisie(err); ok {
		erreur(w, http.StatusBadRequest, msg)
		return false
	}
	if errors.Is(err, parametres.ErrIntrouvable) {
		erreur(w, http.StatusNotFound, "Cet élément n'existe pas.")
		return false
	}
	erreurInterne(w, err)
	return false
}

func (s *Serveur) tracer(r *http.Request, cible, details string) {
	se := sessionDe(r)
	audit.Enregistrer(se.clinique.DB, audit.Entree{UtilisateurID: &se.utilisateur.ID, Identifiant: se.utilisateur.Identifiant,
		Action: audit.ModificationParametres, Cible: cible, Details: details, AdresseIP: ip(r)})
}

// messageSaisie renvoie le texte à montrer pour une erreur de saisie.
func messageSaisie(err error) (string, bool) {
	var e parametres.ErreurSaisie
	if errors.As(err, &e) {
		return string(e), true
	}
	return "", false
}

// verifierCompte contrôle les champs d'un nouveau compte et renvoie le
// message d'erreur à afficher, ou "".
func verifierCompte(identifiant, nomComplet, mdp string) string {
	if err := auth.VerifierIdentifiant(identifiant); err != nil {
		return majuscule(err.Error()) + "."
	}
	nom := strings.TrimSpace(nomComplet)
	if nom == "" || utf8.RuneCountInString(nom) > 100 {
		return "Le nom complet est obligatoire (100 caractères au maximum)."
	}
	if err := auth.VerifierMotDePasse(mdp); err != nil {
		return majuscule(err.Error()) + "."
	}
	return ""
}

// idChemin lit {id} dans l'adresse (0 s'il n'y en a pas).
func idChemin(w http.ResponseWriter, r *http.Request) (int64, bool) {
	brut := r.PathValue("id")
	if brut == "" {
		return 0, true
	}
	id, err := strconv.ParseInt(brut, 10, 64)
	if err != nil || id <= 0 {
		erreur(w, http.StatusNotFound, "Adresse inconnue.")
		return 0, false
	}
	return id, true
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func majuscule(s string) string {
	if s == "" {
		return s
	}
	r, n := utf8.DecodeRuneInString(s)
	return strings.ToUpper(string(r)) + s[n:]
}

// personnelDuGroupe liste les comptes des autres sites du groupe qui
// n'ont pas encore accès à ce site (multi-sites, étape 7).
func (s *Serveur) personnelDuGroupe(w http.ResponseWriter, r *http.Request) {
	l, err := synchro.PersonnelDuGroupe(sessionDe(r).clinique.DB)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	envoyer(w, l)
}

// donnerAccesAuSite ouvre ici le compte d'un autre site du groupe : même
// identifiant, même mot de passe, rôle choisi ici.
func (s *Serveur) donnerAccesAuSite(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Site  string     `json:"site"`
		Ligne int64      `json:"ligne"`
		Role  roles.Role `json:"role"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	if !roles.EstPersonnel(req.Role) {
		erreur(w, http.StatusBadRequest, "Choisissez un rôle dans la liste.")
		return
	}
	se := sessionDe(r)
	id, err := synchro.DonnerAcces(se.clinique.DB, req.Site, req.Ligne, req.Role, se.utilisateur.Identifiant)
	switch {
	case errors.Is(err, synchro.ErrCompteInconnu):
		erreur(w, http.StatusNotFound, "Ce compte n'a pas été reçu des autres sites du groupe.")
	case errors.Is(err, synchro.ErrIdentifiantPris):
		erreur(w, http.StatusConflict, "Un autre compte de votre clinique porte déjà cet identifiant.")
	case err != nil:
		erreurInterne(w, err)
	default:
		w.WriteHeader(http.StatusCreated)
		envoyer(w, map[string]int64{"id": id})
	}
}
