package serveur

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/audit"
	"github.com/christiankass/kassmedical-plus/internal/paiement"
	"github.com/christiankass/kassmedical-plus/internal/pays"
	"github.com/christiankass/kassmedical-plus/internal/plateforme"
	"github.com/christiankass/kassmedical-plus/internal/synchro"
)

// Abonnement payé en ligne (V2, étape 4). Le directeur paie depuis
// « Application kassMedical+ » > Abonnement sur le serveur de la clinique ; la demande passe
// par le serveur en ligne, qui a le jeton du compte pawaPay de
// kassMedical+. Voir plateforme/paiement.go.

func (s *Serveur) resultatAbonnement(w http.ResponseWriter, err error) bool {
	var (
		saisiePlateforme plateforme.ErreurSaisie
		saisiePaiement   paiement.ErreurSaisie
		enLigne          synchro.ErreurEnLigne
	)
	switch {
	case err == nil:
		return true
	case errors.As(err, &saisiePlateforme), errors.As(err, &saisiePaiement), errors.As(err, &enLigne):
		erreur(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, synchro.ErrPasLiee):
		erreur(w, http.StatusBadRequest, "La clinique n'est pas encore reliée au serveur en ligne de kassMedical+.")
	case errors.Is(err, synchro.ErrCertificat):
		erreur(w, http.StatusBadGateway, err.Error())
	case errors.Is(err, paiement.ErrIntrouvable), errors.Is(err, plateforme.ErrAbonnement):
		erreur(w, http.StatusNotFound, "Ce paiement n'existe pas.")
	default:
		erreurInterne(w, err)
	}
	return false
}

// ---------- Serveur de la clinique ----------

// abonnementClinique renvoie ce que le serveur en ligne a dit de
// l'abonnement à son dernier passage.
func (s *Serveur) abonnementClinique(w http.ResponseWriter, r *http.Request) {
	if !s.surLeServeurDeLaClinique(w) {
		return
	}
	db := sessionDe(r).clinique.DB
	e, err := synchro.LireEtat(db)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	ab, err := synchro.Abonnement(db)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	envoyer(w, map[string]any{"liee": e.Liee, "abonnement": ab, "joursAvantFin": plateforme.JoursAvantFin})
}

func (s *Serveur) payerAbonnement(w http.ResponseWriter, r *http.Request) {
	if !s.surLeServeurDeLaClinique(w) {
		return
	}
	var req struct {
		Mois      int    `json:"mois"`
		Telephone string `json:"telephone"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	se := sessionDe(r)
	suivi, err := synchro.PayerAbonnement(r.Context(), clientSynchro, se.clinique.DB, synchro.DemandeAbonnement{
		Clinique: se.clinique.Code, Mois: req.Mois, Telephone: req.Telephone, Auteur: se.utilisateur.NomComplet})
	if !s.resultatAbonnement(w, err) {
		return
	}
	var p paiement.Paiement
	_ = json.Unmarshal(suivi.Paiement, &p)
	audit.Enregistrer(se.clinique.DB, audit.Entree{UtilisateurID: &se.utilisateur.ID, Identifiant: se.utilisateur.Identifiant,
		Action: audit.PaiementAbonnement, Cible: fmt.Sprintf("%d mois", req.Mois),
		Details: fmt.Sprintf("%d %s demandés au %s (%s)", p.Montant, p.Monnaie, p.Telephone, p.NomOperateur), AdresseIP: ip(r)})
	envoyerStatut(w, http.StatusCreated, suivi)
}

func (s *Serveur) suivrePaiementAbonnement(w http.ResponseWriter, r *http.Request) {
	if !s.surLeServeurDeLaClinique(w) {
		return
	}
	se := sessionDe(r)
	suivi, err := synchro.SuivreAbonnement(r.Context(), clientSynchro, se.clinique.DB, se.clinique.Code, r.PathValue("ref"))
	if !s.resultatAbonnement(w, err) {
		return
	}
	envoyer(w, suivi)
}

// ---------- Serveur en ligne : demandes des cliniques ----------

// abonnementDeCle vérifie la clé de liaison et le code de clinique de la
// requête.
func (s *Serveur) abonnementDeCle(w http.ResponseWriter, r *http.Request, code string) (plateforme.Abonnement, bool) {
	cle, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	ab, err := s.Plateforme.VerifierCle(cle)
	if errors.Is(err, plateforme.ErrCleRefusee) {
		erreur(w, http.StatusUnauthorized, "Clé de liaison refusée. Vérifiez-la dans l'espace administrateur de la clinique.")
		return ab, false
	}
	if err != nil {
		erreurInterne(w, err)
		return ab, false
	}
	if code != ab.Code {
		erreur(w, http.StatusForbidden, "Cette clé de liaison n'est pas celle de cette clinique.")
		return ab, false
	}
	return ab, true
}

// suiviAbonnement renvoie le paiement et l'état à jour de l'abonnement.
func (s *Serveur) suiviAbonnement(w http.ResponseWriter, statut int, code string, p paiement.Paiement) {
	ab, err := s.Plateforme.LireAbonnement(code)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	pm, _ := json.Marshal(p)
	etat, _ := json.Marshal(s.Plateforme.Etat(ab))
	envoyerStatut(w, statut, synchro.SuiviAbonnement{Paiement: pm, Abonnement: etat})
}

// recevoirPaiementAbonnement envoie au téléphone du directeur la demande
// de paiement de l'abonnement.
func (s *Serveur) recevoirPaiementAbonnement(w http.ResponseWriter, r *http.Request) {
	if !s.EnLigne {
		erreur(w, http.StatusNotFound, "Adresse inconnue.")
		return
	}
	var d synchro.DemandeAbonnement
	if !lireJSON(w, r, &d) {
		return
	}
	ab, ok := s.abonnementDeCle(w, r, d.Clinique)
	if !ok {
		return
	}
	// Le pays de la clinique (indicatif du téléphone, monnaies) vient de
	// la copie de ses données.
	codePays := ""
	if _, err := os.Stat(s.Cliniques.Chemin(ab.Code)); err == nil {
		if c, err := s.Cliniques.Copie(ab.Code); err == nil {
			_ = c.DB.QueryRow(`SELECT pays FROM clinique LIMIT 1`).Scan(&codePays)
		}
	}
	if _, ok := pays.Trouver(codePays); !ok {
		erreur(w, http.StatusBadRequest, "Les données de la clinique ne sont pas encore arrivées sur le serveur en ligne. Réessayez dans une minute.")
		return
	}
	auteur := strings.TrimSpace(d.Auteur)
	if r := []rune(auteur); len(r) > 80 {
		auteur = string(r[:80])
	}
	p, err := s.Plateforme.PayerAbonnement(r.Context(), ab.Code, d.Mois, d.Telephone, codePays, auteur+" ("+ab.Code+")")
	if !s.resultatAbonnement(w, err) {
		return
	}
	audit.Enregistrer(s.Plateforme.DB, audit.Entree{Identifiant: auteur, Action: audit.PaiementAbonnement, Cible: ab.Code,
		Details: fmt.Sprintf("%d mois, %d %s demandés au %s", d.Mois, p.Montant, p.Monnaie, p.Telephone), AdresseIP: ip(r)})
	s.suiviAbonnement(w, http.StatusCreated, ab.Code, p)
}

func (s *Serveur) suivreAbonnementEnLigne(w http.ResponseWriter, r *http.Request) {
	if !s.EnLigne {
		erreur(w, http.StatusNotFound, "Adresse inconnue.")
		return
	}
	var d struct {
		Clinique  string `json:"clinique"`
		Reference string `json:"reference"`
	}
	if !lireJSON(w, r, &d) {
		return
	}
	ab, ok := s.abonnementDeCle(w, r, d.Clinique)
	if !ok {
		return
	}
	p, err := s.Plateforme.SuivreAbonnement(r.Context(), ab.Code, d.Reference)
	if !s.resultatAbonnement(w, err) {
		return
	}
	s.suiviAbonnement(w, http.StatusOK, ab.Code, p)
}

// SuivreAbonnementsEnBoucle suit les paiements d'abonnement en attente :
// la date de fin est repoussée même si personne ne regarde l'écran.
func (s *Serveur) SuivreAbonnementsEnBoucle(ctx context.Context) {
	for {
		if err := s.Plateforme.SuivreTout(ctx); err != nil && !errors.Is(err, context.Canceled) {
			log.Printf("paiements d'abonnement : %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(IntervalleMobile):
		}
	}
}

// ---------- Serveur en ligne : espace administrateur ----------

// comptePaiementAdmin renvoie le compte pawaPay de kassMedical+ (sans le
// jeton), les pays possibles et les derniers paiements d'abonnement.
func (s *Serveur) comptePaiementAdmin(w http.ResponseWriter, r *http.Request) {
	c, err := paiement.LireCompte(s.Plateforme.DB)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	l, err := s.Plateforme.PaiementsAbonnement("", 30)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	envoyer(w, map[string]any{"compte": c, "pays": s.Plateforme.PaysDuCompte(), "listePays": pays.Liste,
		"paiements": l, "devises": plateforme.Devises, "enLigne": s.EnLigne})
}

func (s *Serveur) enregistrerComptePaiementAdmin(w http.ResponseWriter, r *http.Request) {
	if !s.EnLigne {
		erreur(w, http.StatusBadRequest, "Le compte de paiement de kassMedical+ se règle sur le serveur en ligne.")
		return
	}
	var req struct {
		Mode  string `json:"mode"`
		Jeton string `json:"jeton"`
		Pays  string `json:"pays"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	u := adminDe(r)
	c, err := s.Plateforme.EnregistrerCompte(r.Context(), req.Mode, req.Jeton, u.Identifiant, req.Pays)
	if !s.resultatAbonnement(w, err) {
		return
	}
	detail := "compte pawaPay vérifié (" + c.Mode + ", " + req.Pays + ")"
	if req.Jeton != "" {
		detail += ", nouveau jeton …" + c.JetonFin
	}
	audit.Enregistrer(s.Plateforme.DB, audit.Entree{UtilisateurID: &u.ID, Identifiant: u.Identifiant,
		Action: audit.ComptePaiement, Cible: "pawaPay", Details: detail, AdresseIP: ip(r)})
	envoyer(w, c)
}

func (s *Serveur) retirerComptePaiementAdmin(w http.ResponseWriter, r *http.Request) {
	if _, err := s.Plateforme.DB.Exec(`DELETE FROM paiement_compte`); err != nil {
		erreurInterne(w, err)
		return
	}
	u := adminDe(r)
	audit.Enregistrer(s.Plateforme.DB, audit.Entree{UtilisateurID: &u.ID, Identifiant: u.Identifiant,
		Action: audit.ComptePaiement, Cible: "pawaPay", Details: "compte retiré", AdresseIP: ip(r)})
	w.WriteHeader(http.StatusNoContent)
}

// definirTarif fixe le prix par mois d'une clinique et sa date de fin.
func (s *Serveur) definirTarif(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Prix       int64  `json:"prix"`
		Devise     string `json:"devise"`
		PayeJusqua string `json:"payeJusqua"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	code := r.PathValue("code")
	avant, err := s.Plateforme.LireAbonnement(code)
	if !s.resultatAbonnement(w, err) {
		return
	}
	if !s.resultatAbonnement(w, s.Plateforme.DefinirTarif(code, req.Prix, req.Devise, strings.TrimSpace(req.PayeJusqua))) {
		return
	}
	a, _ := s.Plateforme.LireAbonnement(code)
	details := fmt.Sprintf("%d %s par mois", a.Prix, a.Devise)
	if a.PayeJusqua != avant.PayeJusqua {
		details += ", payé jusqu'au " + a.PayeJusqua
		if a.PayeJusqua == "" {
			details = fmt.Sprintf("%d %s par mois, date de fin effacée", a.Prix, a.Devise)
		}
	}
	u := adminDe(r)
	audit.Enregistrer(s.Plateforme.DB, audit.Entree{UtilisateurID: &u.ID, Identifiant: u.Identifiant,
		Action: audit.TarifAbonnement, Cible: code, Details: details, AdresseIP: ip(r)})
	envoyer(w, FicheAbonnement{Abonnement: a, Utilisation: s.utilisation(code)})
}
