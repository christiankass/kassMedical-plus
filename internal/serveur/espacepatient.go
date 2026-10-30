package serveur

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/christiankass/kassmedical-plus/internal/audit"
	"github.com/christiankass/kassmedical-plus/internal/clinique"
	"github.com/christiankass/kassmedical-plus/internal/espacepatient"
	"github.com/christiankass/kassmedical-plus/internal/laboratoire"
	"github.com/christiankass/kassmedical-plus/internal/parametres"
	"github.com/christiankass/kassmedical-plus/internal/patients"
	"github.com/christiankass/kassmedical-plus/internal/synchro"
)

// L'espace patient (étape 14) : les adresses /api/patient/... sont celles
// du patient connecté ; /api/patients/{id}/acces sont celles de la
// clinique, qui lui donne son code.
//
// Il marche sur le serveur de la clinique et sur le serveur en ligne. Le
// serveur en ligne ne modifie jamais la copie des données : il n'écrit
// pas au journal d'audit (qui est recopié depuis la clinique), seulement
// les sessions et les essais de connexion, qui restent chez lui.

// NomCookiePatient est le cookie de session du patient, distinct de celui
// du personnel : « <code clinique>.<jeton> ».
const NomCookiePatient = "km_patient"

type cleContextePatient struct{}

type sessionPatient struct {
	clinique  *clinique.Clinique
	patientID int64
	jeton     string
}

func sessionPatientDe(r *http.Request) *sessionPatient {
	return r.Context().Value(cleContextePatient{}).(*sessionPatient)
}

// espaceFerme refuse l'espace patient d'une clinique suspendue.
func (s *Serveur) espaceFerme(w http.ResponseWriter, c *clinique.Clinique) bool {
	var suspendue bool
	if s.EnLigne {
		a, err := s.Plateforme.LireAbonnement(c.Code)
		if err != nil {
			erreur(w, http.StatusUnauthorized, "Code clinique, numéro de dossier ou code d'accès incorrect.")
			return true
		}
		suspendue = a.Suspendue
	} else {
		var err error
		if suspendue, _, err = synchro.Suspendue(c.DB); err != nil {
			erreurInterne(w, err)
			return true
		}
		if !suspendue {
			if suspendue, err = clinique.Desactivee(c.DB); err != nil {
				erreurInterne(w, err)
				return true
			}
		}
	}
	if suspendue {
		erreur(w, http.StatusForbidden, "L'espace patient de cette clinique est fermé pour le moment. Renseignez-vous auprès de la clinique.")
	}
	return suspendue
}

// tracerEspace note un événement de l'espace patient au journal de la
// clinique, seulement sur son propre serveur.
func (s *Serveur) tracerEspace(r *http.Request, c *clinique.Clinique, e audit.Entree) {
	if s.EnLigne {
		return
	}
	e.AdresseIP = ip(r)
	audit.Enregistrer(c.DB, e)
}

// patientConnecte n'appelle suivant que si la requête porte une session
// de patient valide.
func (s *Serveur) patientConnecte(suivant http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(NomCookiePatient)
		if err != nil {
			erreur(w, http.StatusUnauthorized, "Veuillez vous connecter.")
			return
		}
		code, jeton, ok := strings.Cut(cookie.Value, ".")
		if !ok {
			erreur(w, http.StatusUnauthorized, "Veuillez vous connecter.")
			return
		}
		c, err := s.Cliniques.Ouvrir(code)
		if err != nil {
			erreur(w, http.StatusUnauthorized, "Veuillez vous connecter.")
			return
		}
		id, err := espacepatient.Session(c.DB, jeton)
		if err != nil {
			if !errors.Is(err, espacepatient.ErrSession) {
				log.Printf("session patient : %v", err)
			}
			effacerCookieNomme(w, NomCookiePatient)
			erreur(w, http.StatusUnauthorized, "Votre session est terminée. Veuillez vous reconnecter.")
			return
		}
		if s.espaceFerme(w, c) {
			return
		}
		ctx := context.WithValue(r.Context(), cleContextePatient{}, &sessionPatient{clinique: c, patientID: id, jeton: jeton})
		suivant(w, r.WithContext(ctx))
	}
}

func (s *Serveur) connexionPatient(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Clinique string `json:"clinique"`
		Numero   string `json:"numero"`
		Code     string `json:"code"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	const incorrect = "Code clinique, numéro de dossier ou code d'accès incorrect."
	c, err := s.Cliniques.Ouvrir(strings.ToLower(strings.TrimSpace(req.Clinique)))
	if err != nil {
		erreur(w, http.StatusUnauthorized, incorrect)
		return
	}
	if s.espaceFerme(w, c) {
		return
	}
	id, numero, err := espacepatient.Authentifier(c.DB, req.Numero, req.Code)
	entree := audit.Entree{Identifiant: "patient " + numero, Cible: numero}
	switch {
	case errors.Is(err, espacepatient.ErrBloque):
		entree.Action = audit.EchecConnexionPatient
		entree.Details = "accès bloqué 15 minutes"
		s.tracerEspace(r, c, entree)
		erreur(w, http.StatusTooManyRequests, "Trop d'essais incorrects : votre accès est bloqué pendant 15 minutes.")
		return
	case errors.Is(err, espacepatient.ErrIdentifiants):
		if numero != "" {
			entree.Action = audit.EchecConnexionPatient
			s.tracerEspace(r, c, entree)
		}
		erreur(w, http.StatusUnauthorized, incorrect)
		return
	case err != nil:
		erreurInterne(w, err)
		return
	}
	jeton, err := espacepatient.OuvrirSession(c.DB, id)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	entree.Action = audit.ConnexionPatient
	s.tracerEspace(r, c, entree)
	http.SetCookie(w, &http.Cookie{
		Name:     NomCookiePatient,
		Value:    c.Code + "." + jeton,
		Path:     "/",
		HttpOnly: true,
		Secure:   r.TLS != nil,
		SameSite: http.SameSiteStrictMode,
	})
	s.envoyerMoiPatient(w, c, id)
}

func (s *Serveur) deconnexionPatient(w http.ResponseWriter, r *http.Request) {
	se := sessionPatientDe(r)
	if err := espacepatient.FermerSession(se.clinique.DB, se.jeton); err != nil {
		erreurInterne(w, err)
		return
	}
	effacerCookieNomme(w, NomCookiePatient)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Serveur) moiPatient(w http.ResponseWriter, r *http.Request) {
	se := sessionPatientDe(r)
	s.envoyerMoiPatient(w, se.clinique, se.patientID)
}

// envoyerMoiPatient renvoie le patient, sa clinique et, sur le serveur en
// ligne, la date des dernières données reçues de la clinique.
func (s *Serveur) envoyerMoiPatient(w http.ResponseWriter, c *clinique.Clinique, id int64) {
	moi, err := espacepatient.LireMoi(c.DB, id)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	coord, err := parametres.LireCoordonnees(c.DB)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	rep := map[string]any{
		"patient": moi,
		"clinique": map[string]any{"code": c.Code, "nom": coord.Nom, "logo": coord.Logo, "adresse": coord.Adresse,
			"telephone": coord.Telephone, "monnaie": coord.Monnaie},
		"enLigne":  s.EnLigne,
		"paiement": infosPaiementPatient(c.DB),
	}
	if s.EnLigne {
		if a, err := s.Plateforme.LireAbonnement(c.Code); err == nil {
			rep["misAJourLe"] = a.DerniereSynchro
		}
	}
	envoyer(w, rep)
}

func (s *Serveur) dossierPatient(w http.ResponseWriter, r *http.Request) {
	se := sessionPatientDe(r)
	d, err := espacepatient.LireDossier(se.clinique.DB, se.patientID)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	envoyer(w, d)
}

func (s *Serveur) facturePatient(w http.ResponseWriter, r *http.Request) {
	id, ok := idChemin2(w, r, "id")
	if !ok {
		return
	}
	se := sessionPatientDe(r)
	f, err := espacepatient.LireFacture(se.clinique.DB, se.patientID, id)
	if errors.Is(err, espacepatient.ErrIntrouvable) {
		erreur(w, http.StatusNotFound, "Facture introuvable.")
		return
	}
	if err != nil {
		erreurInterne(w, err)
		return
	}
	enCours, err := s.demandeEnCoursPatient(se.clinique.DB, se.patientID, id)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	envoyer(w, map[string]any{"facture": f, "enCours": enCours})
}

func (s *Serveur) imagePatient(w http.ResponseWriter, r *http.Request) {
	id, ok := idChemin2(w, r, "id")
	if !ok {
		return
	}
	did, ok := idChemin2(w, r, "did")
	if !ok {
		return
	}
	se := sessionPatientDe(r)
	d, contenu, err := laboratoire.ImageDuPatient(se.clinique.DB, se.patientID, id, did)
	if errors.Is(err, laboratoire.ErrIntrouvable) || errors.Is(err, patients.ErrIntrouvable) {
		erreur(w, http.StatusNotFound, "Image introuvable.")
		return
	}
	if err != nil {
		erreurInterne(w, err)
		return
	}
	h := w.Header()
	h.Set("Content-Type", d.Type)
	h.Set("Content-Disposition", "inline; filename*=UTF-8''"+url.PathEscape(d.NomFichier))
	h.Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; style-src 'unsafe-inline'; frame-ancestors 'self'")
	h.Set("X-Frame-Options", "SAMEORIGIN")
	h.Set("Cache-Control", "no-store")
	w.Write(contenu)
}

// ---------- Côté clinique ----------

// accesPatient dit si le patient a un accès à son espace, et donne les
// adresses où il le trouve.
func (s *Serveur) accesPatient(w http.ResponseWriter, r *http.Request) {
	id, ok := idPatient(w, r)
	if !ok {
		return
	}
	db := sessionDe(r).clinique.DB
	if _, err := patients.Lire(db, id); !s.resultatPatient(w, err) {
		return
	}
	a, err := espacepatient.LireAcces(db, id)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	rep := s.adressesEspace(r)
	rep["acces"] = a
	envoyer(w, rep)
}

// adressesEspace renvoie le code de la clinique et l'adresse du serveur
// en ligne, si la clinique y est reliée.
func (s *Serveur) adressesEspace(r *http.Request) map[string]any {
	c := sessionDe(r).clinique
	rep := map[string]any{"codeClinique": c.Code, "adresseEnLigne": "", "adresseLocale": adresseLocale(r)}
	if e, err := synchro.LireEtat(c.DB); err == nil && e.Liee {
		rep["adresseEnLigne"] = strings.TrimRight(e.Adresse, "/")
	}
	return rep
}

// adresseLocale renvoie l'adresse du serveur sur le réseau de la
// clinique, telle qu'un téléphone branché sur son Wi-Fi peut l'ouvrir.
// Quand le poste de l'accueil est le serveur lui-même (adresse
// « localhost »), on prend l'adresse de l'ordinateur sur le réseau.
func adresseLocale(r *http.Request) string {
	schema := "http"
	if r.TLS != nil {
		schema = "https"
	}
	hote, port, err := net.SplitHostPort(r.Host)
	if err != nil {
		hote, port = r.Host, ""
	}
	if a := net.ParseIP(hote); (a != nil && a.IsLoopback()) || strings.EqualFold(hote, "localhost") {
		if reseau := adresseReseau(); reseau != "" {
			hote = reseau
		}
	}
	if port != "" {
		hote = net.JoinHostPort(hote, port)
	}
	return schema + "://" + hote
}

// adresseReseau renvoie la première adresse IPv4 privée de l'ordinateur
// (192.168.x.x, 10.x.x.x…), ou rien.
func adresseReseau() string {
	adresses, err := net.InterfaceAddrs()
	if err != nil {
		return ""
	}
	for _, a := range adresses {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsPrivate() {
			return n.IP.String()
		}
	}
	return ""
}

// donnerCodePatient crée l'accès du patient ou lui donne un nouveau code.
// Le code n'est renvoyé qu'ici, une seule fois, pour la fiche à imprimer.
func (s *Serveur) donnerCodePatient(w http.ResponseWriter, r *http.Request) {
	id, ok := idPatient(w, r)
	if !ok {
		return
	}
	se := sessionDe(r)
	db := se.clinique.DB
	avant, err := espacepatient.LireAcces(db, id)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	code, err := espacepatient.DonnerCode(db, id, se.utilisateur.NomComplet)
	if !s.resultatEspace(w, err) {
		return
	}
	p, err := patients.Lire(db, id)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	coord, err := parametres.LireCoordonnees(db)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	details := "accès créé"
	if avant != nil && avant.Actif {
		details = "nouveau code (l'ancien ne marche plus)"
	} else if avant != nil {
		details = "accès rouvert"
	}
	s.tracerPatient(r, audit.AccesPatient, p.Numero, details)
	rep := s.adressesEspace(r)
	rep["code"] = code
	rep["patient"] = map[string]any{"numero": p.Numero, "nomComplet": p.NomComplet(), "sexe": p.Sexe}
	rep["clinique"] = coord
	envoyerStatut(w, http.StatusCreated, rep)
}

func (s *Serveur) retirerAccesPatient(w http.ResponseWriter, r *http.Request) {
	id, ok := idPatient(w, r)
	if !ok {
		return
	}
	se := sessionDe(r)
	if !s.resultatEspace(w, espacepatient.Retirer(se.clinique.DB, id, se.utilisateur.NomComplet)) {
		return
	}
	s.tracerPatient(r, audit.RetraitAccesPatient, s.numero(r, id), "")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Serveur) resultatEspace(w http.ResponseWriter, err error) bool {
	var saisie espacepatient.ErreurSaisie
	switch {
	case err == nil:
		return true
	case errors.Is(err, espacepatient.ErrIntrouvable):
		erreur(w, http.StatusNotFound, "Dossier introuvable.")
	case errors.As(err, &saisie):
		erreur(w, http.StatusBadRequest, string(saisie))
	default:
		erreurInterne(w, err)
	}
	return false
}
