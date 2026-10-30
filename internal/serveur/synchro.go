package serveur

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/audit"
	"github.com/christiankass/kassmedical-plus/internal/clinique"
	"github.com/christiankass/kassmedical-plus/internal/parametres"
	"github.com/christiankass/kassmedical-plus/internal/plateforme"
	"github.com/christiankass/kassmedical-plus/internal/statistiques"
	"github.com/christiankass/kassmedical-plus/internal/synchro"
)

// Synchronisation avec le serveur en ligne (étape 6).
//
// Le même programme tourne dans chaque clinique et sur le serveur en
// ligne (option -en-ligne). Le serveur de la clinique envoie ses données ;
// le serveur en ligne en garde une copie et dit si la clinique est
// suspendue. Seule la clinique modifie ses données.

// IntervalleSynchro est le temps entre deux envois.
const IntervalleSynchro = 30 * time.Second

// envois empêche deux envois en même temps (boucle et bouton).
var envois sync.Mutex

// clientSynchro envoie les paquets au serveur en ligne.
var clientSynchro = &http.Client{Timeout: 3 * time.Minute}

// Synchroniser envoie au serveur en ligne ce qui attend dans chaque
// clinique liée.
func (s *Serveur) Synchroniser(ctx context.Context) {
	codes, err := s.Cliniques.Codes()
	if err != nil {
		log.Printf("synchronisation : %v", err)
		return
	}
	for _, code := range codes {
		if err := s.synchroniserClinique(ctx, code); err != nil && !errors.Is(err, context.Canceled) {
			log.Printf("synchronisation de %s : %v", code, err)
		}
	}
}

func (s *Serveur) synchroniserClinique(ctx context.Context, code string) error {
	c, err := s.Cliniques.Ouvrir(code)
	if err != nil {
		return err
	}
	envois.Lock()
	defer envois.Unlock()
	return synchro.Envoyer(ctx, clientSynchro, c.DB, code, clinique.VersionSchema())
}

// SynchroniserEnBoucle envoie les données toutes les IntervalleSynchro,
// jusqu'à la fin du contexte. Sans internet, l'envoi échoue et les
// changements attendent le passage suivant.
func (s *Serveur) SynchroniserEnBoucle(ctx context.Context) {
	for {
		s.Synchroniser(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(IntervalleSynchro):
		}
	}
}

// cliniqueFermee répond à la place de la page quand kassMedical+ a
// suspendu la clinique. Sur le serveur en ligne, c'est distanceFermee.
func (s *Serveur) cliniqueFermee(w http.ResponseWriter, c *clinique.Clinique) bool {
	if desactivee, err := clinique.Desactivee(c.DB); err != nil || desactivee {
		if err != nil {
			erreurInterne(w, err)
		} else {
			erreur(w, http.StatusForbidden, "Cette clinique est désactivée. Contactez kassMedical+.")
		}
		return true
	}
	suspendue, motif, err := synchro.Suspendue(c.DB)
	if err != nil {
		erreurInterne(w, err)
		return true
	}
	if suspendue {
		msg := "L'accès à kassMedical+ est suspendu pour cette clinique. Contactez kassMedical+."
		if motif != "" {
			msg += " Motif : " + motif
		}
		erreur(w, http.StatusForbidden, msg)
		return true
	}
	return false
}

// ---------- Serveur de la clinique ----------

// etatSynchro montre au directeur où en est l'envoi des données.
func (s *Serveur) etatSynchro(w http.ResponseWriter, r *http.Request) {
	e, err := synchro.LireEtat(sessionDe(r).clinique.DB)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	e.Motif = ""
	envoyer(w, e)
}

func (s *Serveur) cliniqueAdmin(w http.ResponseWriter, r *http.Request) (*clinique.Clinique, bool) {
	if s.EnLigne {
		erreur(w, http.StatusBadRequest, "La liaison se règle sur le serveur de la clinique.")
		return nil, false
	}
	c, err := s.Cliniques.Ouvrir(r.PathValue("code"))
	if err != nil {
		erreur(w, http.StatusNotFound, "Clinique inconnue.")
		return nil, false
	}
	return c, true
}

func (s *Serveur) liaisonAdmin(w http.ResponseWriter, r *http.Request) {
	c, ok := s.cliniqueAdmin(w, r)
	if !ok {
		return
	}
	e, err := synchro.LireEtat(c.DB)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	envoyer(w, e)
}

// lierClinique relie la clinique au serveur en ligne, puis essaie tout
// de suite un premier envoi.
func (s *Serveur) lierClinique(w http.ResponseWriter, r *http.Request) {
	c, ok := s.cliniqueAdmin(w, r)
	if !ok {
		return
	}
	var req struct {
		Adresse string `json:"adresse"`
		Cle     string `json:"cle"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	if err := synchro.Lier(c.DB, c.Code, req.Adresse, req.Cle); err != nil {
		erreur(w, http.StatusBadRequest, majuscule(err.Error())+".")
		return
	}
	u := adminDe(r)
	audit.Enregistrer(s.Plateforme.DB, audit.Entree{UtilisateurID: &u.ID, Identifiant: u.Identifiant,
		Action: audit.LiaisonEnLigne, Cible: c.Code, Details: strings.TrimSpace(req.Adresse), AdresseIP: ip(r)})
	s.envoyerMaintenant(w, r, c)
}

// envoyerMaintenant envoie tout de suite, sans attendre la boucle.
func (s *Serveur) envoyerMaintenant(w http.ResponseWriter, r *http.Request, c *clinique.Clinique) {
	ctx, annuler := context.WithTimeout(r.Context(), 2*time.Minute)
	defer annuler()
	s.synchroniserClinique(ctx, c.Code) // l'erreur éventuelle est dans l'état
	e, err := synchro.LireEtat(c.DB)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	envoyer(w, e)
}

func (s *Serveur) envoyerClinique(w http.ResponseWriter, r *http.Request) {
	if c, ok := s.cliniqueAdmin(w, r); ok {
		s.envoyerMaintenant(w, r, c)
	}
}

func (s *Serveur) delierClinique(w http.ResponseWriter, r *http.Request) {
	c, ok := s.cliniqueAdmin(w, r)
	if !ok {
		return
	}
	if err := synchro.Delier(c.DB); err != nil {
		erreurInterne(w, err)
		return
	}
	u := adminDe(r)
	audit.Enregistrer(s.Plateforme.DB, audit.Entree{UtilisateurID: &u.ID, Identifiant: u.Identifiant,
		Action: audit.LiaisonEnLigne, Cible: c.Code, Details: "liaison arrêtée", AdresseIP: ip(r)})
	e, _ := synchro.LireEtat(c.DB)
	envoyer(w, e)
}

// ---------- Serveur en ligne ----------

// TailleEnvoiMax limite la taille d'un paquet reçu (compressé).
const TailleEnvoiMax = 32 << 20

// recevoir recopie un paquet envoyé par une clinique.
func (s *Serveur) recevoir(w http.ResponseWriter, r *http.Request) {
	if !s.EnLigne {
		erreur(w, http.StatusNotFound, "Adresse inconnue.")
		return
	}
	cle, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	ab, err := s.Plateforme.VerifierCle(cle)
	if errors.Is(err, plateforme.ErrCleRefusee) {
		log.Printf("synchronisation refusée depuis %s : clé de liaison fausse", ip(r))
		erreur(w, http.StatusUnauthorized, "Clé de liaison refusée. Vérifiez-la dans l'espace administrateur de la clinique.")
		return
	}
	if err != nil {
		erreurInterne(w, err)
		return
	}
	p, err := synchro.LirePaquet(r, TailleEnvoiMax)
	if err != nil {
		erreur(w, http.StatusBadRequest, "Envoi illisible.")
		return
	}
	if p.Clinique != ab.Code {
		erreur(w, http.StatusForbidden, "Cette clé de liaison n'est pas celle de cette clinique.")
		return
	}
	if p.Schema > clinique.VersionSchema() {
		erreur(w, http.StatusConflict, "Le serveur en ligne n'est pas encore à jour : les données partiront après sa mise à jour.")
		return
	}
	if len(p.Lignes) > 0 {
		c, err := s.Cliniques.Copie(ab.Code)
		if err != nil {
			erreurInterne(w, err)
			return
		}
		if err := synchro.Appliquer(r.Context(), c.DB, p); err != nil {
			erreurInterne(w, err)
			return
		}
	}
	if err := s.Plateforme.NoterReception(ab.Code, len(p.Lignes), p.EnAttente); err != nil {
		erreurInterne(w, err)
		return
	}
	etat, _ := json.Marshal(s.Plateforme.Etat(ab))
	envoyer(w, synchro.Reponse{Recues: len(p.Lignes), Suspendue: ab.Suspendue, Motif: ab.Motif, Abonnement: etat})
}

// FicheAbonnement est ce que l'administrateur voit d'une clinique en
// ligne : son abonnement et son utilisation, en nombres seulement.
type FicheAbonnement struct {
	plateforme.Abonnement
	Utilisation *Utilisation `json:"utilisation"`
}

// Utilisation résume l'activité d'une clinique, sans aucune donnée de
// patient.
type Utilisation struct {
	Patients            int     `json:"patients"`
	Comptes             int     `json:"comptes"`
	PassagesDuMois      int     `json:"passagesDuMois"`
	ConsultationsDuMois int     `json:"consultationsDuMois"`
	DerniereActivite    string  `json:"derniereActivite"`
	TailleMo            float64 `json:"tailleMo"`
}

func (s *Serveur) utilisation(code string) *Utilisation {
	chemin := s.Cliniques.Chemin(code)
	info, err := os.Stat(chemin)
	if err != nil {
		return nil // rien reçu encore
	}
	c, err := s.Cliniques.Copie(code)
	if err != nil {
		log.Printf("utilisation de %s : %v", code, err)
		return nil
	}
	u := &Utilisation{TailleMo: float64(info.Size()) / (1 << 20)}
	mois := time.Now().UTC().Format("2006-01")
	c.DB.QueryRow(`SELECT count(*) FROM patients WHERE actif = 1`).Scan(&u.Patients)
	c.DB.QueryRow(`SELECT count(*) FROM utilisateurs WHERE actif = 1`).Scan(&u.Comptes)
	c.DB.QueryRow(`SELECT count(*) FROM passages WHERE substr(arrive_le, 1, 7) = ?`, mois).Scan(&u.PassagesDuMois)
	c.DB.QueryRow(`SELECT count(*) FROM consultations WHERE substr(commence_le, 1, 7) = ?`, mois).Scan(&u.ConsultationsDuMois)
	c.DB.QueryRow(`SELECT coalesce(max(horodatage), '') FROM journal_audit`).Scan(&u.DerniereActivite)
	return u
}

func (s *Serveur) enLigneSeulement(w http.ResponseWriter) bool {
	if !s.EnLigne {
		erreur(w, http.StatusBadRequest, "Les abonnements se gèrent sur le serveur en ligne.")
		return false
	}
	return true
}

func (s *Serveur) abonnements(w http.ResponseWriter, r *http.Request) {
	if !s.enLigneSeulement(w) {
		return
	}
	l, err := s.Plateforme.Abonnements()
	if err != nil {
		erreurInterne(w, err)
		return
	}
	fiches := []FicheAbonnement{}
	for _, a := range l {
		fiches = append(fiches, FicheAbonnement{Abonnement: a, Utilisation: s.utilisation(a.Code)})
	}
	envoyer(w, fiches)
}

func (s *Serveur) creerAbonnement(w http.ResponseWriter, r *http.Request) {
	if !s.enLigneSeulement(w) {
		return
	}
	var req struct {
		Code string `json:"code"`
		Nom  string `json:"nom"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	req.Code = strings.ToLower(strings.TrimSpace(req.Code))
	req.Nom = strings.TrimSpace(req.Nom)
	if !clinique.CodeValide(req.Code) {
		erreur(w, http.StatusBadRequest, "Le code doit être celui de la clinique sur son serveur : lettres et chiffres sans accent (par exemple BB2026).")
		return
	}
	if req.Nom == "" {
		erreur(w, http.StatusBadRequest, "Le nom de la clinique est obligatoire.")
		return
	}
	if _, err := s.Plateforme.LireAbonnement(req.Code); err == nil {
		erreur(w, http.StatusConflict, "Cette clinique a déjà un abonnement.")
		return
	}
	cle, err := s.Plateforme.CreerAbonnement(req.Code, req.Nom)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	u := adminDe(r)
	audit.Enregistrer(s.Plateforme.DB, audit.Entree{UtilisateurID: &u.ID, Identifiant: u.Identifiant,
		Action: audit.CreationAbonnement, Cible: req.Code, Details: req.Nom, AdresseIP: ip(r)})
	w.WriteHeader(http.StatusCreated)
	envoyer(w, map[string]string{"cle": s.avecEmpreinte(cle)})
}

// avecEmpreinte ajoute à la clé de liaison l'empreinte du certificat
// fabriqué par le serveur en ligne.
func (s *Serveur) avecEmpreinte(cle string) string {
	if s.EmpreinteCertificat == "" {
		return cle
	}
	return cle + "." + s.EmpreinteCertificat
}

func (s *Serveur) nouvelleCle(w http.ResponseWriter, r *http.Request) {
	if !s.enLigneSeulement(w) {
		return
	}
	code := r.PathValue("code")
	cle, err := s.Plateforme.NouvelleCle(code)
	if errors.Is(err, plateforme.ErrAbonnement) {
		erreur(w, http.StatusNotFound, "Abonnement inconnu.")
		return
	}
	if err != nil {
		erreurInterne(w, err)
		return
	}
	u := adminDe(r)
	audit.Enregistrer(s.Plateforme.DB, audit.Entree{UtilisateurID: &u.ID, Identifiant: u.Identifiant,
		Action: audit.NouvelleCleLiaison, Cible: code, AdresseIP: ip(r)})
	envoyer(w, map[string]string{"cle": s.avecEmpreinte(cle)})
}

func (s *Serveur) suspendre(w http.ResponseWriter, r *http.Request) {
	if !s.enLigneSeulement(w) {
		return
	}
	var req struct {
		Suspendue bool   `json:"suspendue"`
		Motif     string `json:"motif"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	code := r.PathValue("code")
	req.Motif = strings.TrimSpace(req.Motif)
	if req.Suspendue && req.Motif == "" {
		erreur(w, http.StatusBadRequest, "Indiquez le motif de la suspension : il sera affiché à la clinique.")
		return
	}
	err := s.Plateforme.Suspendre(code, req.Suspendue, req.Motif)
	if errors.Is(err, plateforme.ErrAbonnement) {
		erreur(w, http.StatusNotFound, "Abonnement inconnu.")
		return
	}
	if err != nil {
		erreurInterne(w, err)
		return
	}
	action := audit.ReactivationClinique
	if req.Suspendue {
		action = audit.SuspensionClinique
	}
	u := adminDe(r)
	audit.Enregistrer(s.Plateforme.DB, audit.Entree{UtilisateurID: &u.ID, Identifiant: u.Identifiant,
		Action: action, Cible: code, Details: req.Motif, AdresseIP: ip(r)})
	a, _ := s.Plateforme.LireAbonnement(code)
	envoyer(w, FicheAbonnement{Abonnement: a, Utilisation: s.utilisation(code)})
}

// envoyerAuGroupe renvoie à un site les dossiers médicaux des autres
// sites de son groupe (multi-sites, étape 3). Le site dit où il en est
// pour chacun ; on lui envoie la suite, par paquets.
func (s *Serveur) envoyerAuGroupe(w http.ResponseWriter, r *http.Request) {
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
	var d synchro.DemandeGroupe
	if !lireJSON(w, r, &d) {
		return
	}
	if d.Clinique != ab.Code {
		erreur(w, http.StatusForbidden, "Cette clé de liaison n'est pas celle de cette clinique.")
		return
	}
	if ab.Suspendue {
		erreur(w, http.StatusForbidden, "L'accès à kassMedical+ est suspendu pour cette clinique.")
		return
	}
	rep := synchro.ReponseGroupe{Sites: []synchro.SiteDuGroupe{}, Lignes: []synchro.LignePartagee{}}
	if ab.GroupeID == nil {
		envoyer(w, rep) // pas de groupe : rien à partager
		return
	}
	g, err := s.Plateforme.LireGroupe(*ab.GroupeID)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	rep.Groupe = g.Nom
	reste := synchro.LignesMax
	for _, code := range g.Sites {
		if code == ab.Code {
			continue
		}
		if _, err := os.Stat(s.Cliniques.Chemin(code)); err != nil {
			continue // ce site n'a encore rien envoyé
		}
		c, site, err := s.siteDuGroupe(code)
		if err != nil {
			erreurInterne(w, err)
			return
		}
		for _, mois := range statistiques.MoisDuGroupe() {
			r, err := statistiques.Resumer(c.DB, mois)
			if err != nil {
				erreurInterne(w, err)
				return
			}
			site.Chiffres = append(site.Chiffres, r)
		}
		rep.Sites = append(rep.Sites, site)
		if reste == 0 {
			rep.Suite = true
			continue
		}
		l, suite, err := synchro.LignesDuGroupe(c.DB, code, d.Curseurs[code], reste, synchro.TailleMax)
		if err != nil {
			erreurInterne(w, err)
			return
		}
		rep.Lignes = append(rep.Lignes, l...)
		reste -= len(l)
		rep.Suite = rep.Suite || suite
	}
	envoyer(w, rep)
}

// siteDuGroupe ouvre, sur le serveur en ligne, la copie d'un site et dit
// qui il est.
func (s *Serveur) siteDuGroupe(code string) (*clinique.Clinique, synchro.SiteDuGroupe, error) {
	c, err := s.Cliniques.Copie(code)
	if err != nil {
		return nil, synchro.SiteDuGroupe{}, err
	}
	site := synchro.SiteDuGroupe{Code: code}
	site.Marque, _ = parametres.MarqueSite(c.DB)
	// c.Nom est vide si la copie a été ouverte avant de recevoir quoi que
	// ce soit : on relit le nom reçu, ou celui de l'abonnement.
	c.DB.QueryRow(`SELECT nom FROM clinique LIMIT 1`).Scan(&site.Nom)
	a, _ := s.Plateforme.LireAbonnement(code)
	if site.Nom == "" {
		site.Nom = a.Nom
	}
	site.CopieDu = a.DerniereSynchro
	return c, site, nil
}
