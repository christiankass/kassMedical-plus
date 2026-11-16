package serveur

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/accueil"
	"github.com/christiankass/kassmedical-plus/internal/appel"
	"github.com/christiankass/kassmedical-plus/internal/audit"
	"github.com/christiankass/kassmedical-plus/internal/consultations"
	"github.com/christiankass/kassmedical-plus/internal/parametres"
	"github.com/christiankass/kassmedical-plus/internal/patients"
	"github.com/christiankass/kassmedical-plus/internal/plateforme"
	"github.com/christiankass/kassmedical-plus/internal/synchro"
)

// Appel de téléconsultation (V2, étape 6).
//
// La page de l'appel est toujours celle du serveur en ligne : elle est en
// HTTPS (le navigateur n'ouvre la caméra qu'ainsi) et les deux personnes
// s'y retrouvent, où qu'elles soient. On y entre avec une invitation
// signée, demandée par le serveur de la clinique (médecin) ou par
// l'espace patient.

// DelaiAttenteAppel est le temps maximal d'une attente de messages : la
// page redemande aussitôt après.
const DelaiAttenteAppel = 25 * time.Second

// ---------- Médecin (serveur de la clinique) ----------

// inviterMedecin renvoie l'adresse de l'appel d'une téléconsultation
// ouverte par ce médecin.
func (s *Serveur) inviterMedecin(w http.ResponseWriter, r *http.Request) {
	id, ok := idChemin(w, r)
	if !ok {
		return
	}
	se := sessionDe(r)
	db := se.clinique.DB
	c, err := consultations.Lire(db, id)
	if !s.resultatConsultation(w, err) {
		return
	}
	tele, err := teleconsultationDe(db, c)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	switch {
	case tele == nil:
		erreur(w, http.StatusBadRequest, "Cette consultation n'est pas une téléconsultation.")
		return
	case c.MedecinID != se.utilisateur.ID:
		erreur(w, http.StatusForbidden, "Seul le médecin de la consultation peut appeler le patient.")
		return
	case c.Statut != "ouverte":
		erreur(w, http.StatusBadRequest, "La consultation est clôturée : l'appel est terminé.")
		return
	}
	coord, err := parametres.LireCoordonnees(db)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	inv := synchro.Invitation{Clinique: se.clinique.Code, RendezVous: tele.RendezVousID, Role: appel.Medecin,
		Nom: se.utilisateur.NomComplet, Autre: c.Patient.NomComplet, NomClinique: coord.Nom}
	adresse, ok := s.inviter(w, r, db, inv)
	if !ok {
		return
	}
	s.tracerPatient(r, audit.AppelTeleconsultation, c.Patient.Numero, "appel de la consultation n° "+itoa(c.ID))
	envoyer(w, map[string]string{"adresse": adresse})
}

// inviter obtient l'invitation : directement sur le serveur en ligne,
// en la demandant au serveur en ligne sinon.
func (s *Serveur) inviter(w http.ResponseWriter, r *http.Request, db *sql.DB, inv synchro.Invitation) (string, bool) {
	if s.EnLigne {
		if s.Appels == nil {
			erreur(w, http.StatusServiceUnavailable, "Les appels ne sont pas disponibles sur ce serveur.")
			return "", false
		}
		return "/#/appel/" + s.Appels.Signer(jetonDe(inv)), true
	}
	adresse, err := synchro.InviterAppel(r.Context(), clientSynchro, db, inv)
	switch {
	case errors.Is(err, synchro.ErrSansLiaison):
		erreur(w, http.StatusBadRequest, "La clinique n'est pas reliée au serveur en ligne de kassMedical+ : l'appel passe par lui. Demandez à kassMedical+ de la relier.")
		return "", false
	case errors.Is(err, synchro.ErrAppelsAbsents):
		erreur(w, http.StatusBadRequest, "Le serveur en ligne de kassMedical+ n'est pas encore à jour pour les appels. Réessayez plus tard.")
		return "", false
	case err != nil:
		erreur(w, http.StatusBadGateway, "Impossible de préparer l'appel : "+err.Error())
		return "", false
	}
	return adresse, true
}

func jetonDe(inv synchro.Invitation) appel.Jeton {
	return appel.Jeton{Clinique: inv.Clinique, RendezVous: inv.RendezVous, Role: inv.Role, Nom: tronquerTexte(inv.Nom, 120),
		Autre: tronquerTexte(inv.Autre, 120), NomClinique: tronquerTexte(inv.NomClinique, 120)}
}

func tronquerTexte(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// ---------- Patient (espace patient, en ligne ou à la clinique) ----------

// rendezVousAppelable vérifie que le patient peut rejoindre l'appel de ce
// rendez-vous : le sien, en téléconsultation, pas annulé, aujourd'hui (à
// un jour près : le serveur en ligne n'est pas forcément à l'heure de la
// clinique) et payé s'il y a quelque chose à payer.
func rendezVousAppelable(db *sql.DB, patientID, rdvID int64) (*accueil.RendezVous, error) {
	rdv, err := accueil.LireRendezVous(db, rdvID)
	if errors.Is(err, accueil.ErrIntrouvable) || (err == nil && rdv.Patient.ID != patientID) {
		return nil, accueil.ErrIntrouvable
	}
	if err != nil {
		return nil, err
	}
	if !rdv.Teleconsultation {
		return nil, accueil.ErreurSaisie("Ce rendez-vous n'est pas une téléconsultation : venez à la clinique.")
	}
	if rdv.Statut == "annule" || rdv.Statut == "absent" {
		return nil, accueil.ErreurSaisie("Ce rendez-vous a été annulé. Appelez la clinique.")
	}
	jour, err := time.ParseInLocation("2006-01-02", rdv.Debut[:10], time.UTC)
	if err != nil {
		return nil, err
	}
	ecart := time.Since(jour).Hours()
	if ecart < -24 {
		return nil, accueil.ErreurSaisie("L'appel s'ouvre le jour du rendez-vous. Revenez ici ce jour-là.")
	}
	if ecart > 72 {
		return nil, accueil.ErreurSaisie("Ce rendez-vous est passé.")
	}
	return rdv, nil
}

// inviterPatient renvoie l'adresse de l'appel d'une téléconsultation du
// patient connecté.
func (s *Serveur) inviterPatient(w http.ResponseWriter, r *http.Request) {
	id, ok := idChemin2(w, r, "id")
	if !ok {
		return
	}
	se := sessionPatientDe(r)
	db := se.clinique.DB
	rdv, err := rendezVousAppelable(db, se.patientID, id)
	if !s.resultatAccueil(w, err) {
		return
	}
	if !s.verifierPaiementAppel(w, db, rdv) {
		return
	}
	p, err := patients.Lire(db, se.patientID)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	coord, err := parametres.LireCoordonnees(db)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	inv := synchro.Invitation{Clinique: se.clinique.Code, RendezVous: rdv.ID, Role: appel.Patient,
		Nom: p.NomComplet(), Autre: rdv.Medecin, NomClinique: coord.Nom}
	adresse, ok := s.inviter(w, r, db, inv)
	if !ok {
		return
	}
	envoyer(w, map[string]string{"adresse": adresse})
}

// ---------- Serveur en ligne ----------

// invitationClinique donne une invitation au serveur d'une clinique, qui
// prouve qui il est avec sa clé de liaison.
func (s *Serveur) invitationClinique(w http.ResponseWriter, r *http.Request) {
	if !s.EnLigne || s.Appels == nil {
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
	var req synchro.Invitation
	if !lireJSON(w, r, &req) {
		return
	}
	switch {
	case req.Clinique != ab.Code:
		erreur(w, http.StatusForbidden, "Cette clé de liaison n'est pas celle de cette clinique.")
		return
	case ab.Suspendue:
		erreur(w, http.StatusForbidden, "L'accès à kassMedical+ est suspendu pour cette clinique.")
		return
	case req.RendezVous <= 0 || (req.Role != appel.Medecin && req.Role != appel.Patient):
		erreur(w, http.StatusBadRequest, "Demande d'appel incomplète.")
		return
	}
	envoyer(w, synchro.ReponseInvitation{Jeton: s.Appels.Signer(jetonDe(req))})
}

// jetonAppel lit l'invitation de l'adresse.
func (s *Serveur) jetonAppel(w http.ResponseWriter, r *http.Request) (appel.Jeton, bool) {
	if !s.EnLigne || s.Appels == nil {
		erreur(w, http.StatusNotFound, "Les appels passent par le serveur en ligne de kassMedical+.")
		return appel.Jeton{}, false
	}
	j, err := s.Appels.Lire(r.PathValue("jeton"))
	if err != nil {
		erreur(w, http.StatusForbidden, "Ce lien d'appel n'est plus valable. Rouvrez l'appel depuis kassMedical+.")
		return j, false
	}
	if a, err := s.Plateforme.LireAbonnement(j.Clinique); err == nil && a.Suspendue {
		erreur(w, http.StatusForbidden, "L'accès à kassMedical+ est suspendu pour cette clinique.")
		return j, false
	}
	return j, true
}

// infosAppel donne à la page de l'appel les noms et les relais à utiliser.
func (s *Serveur) infosAppel(w http.ResponseWriter, r *http.Request) {
	j, ok := s.jetonAppel(w, r)
	if !ok {
		return
	}
	hote := r.Host
	if h, _, err := net.SplitHostPort(hote); err == nil {
		hote = h
	}
	envoyer(w, map[string]any{
		"role": j.Role, "nom": j.Nom, "autre": j.Autre, "clinique": j.NomClinique,
		"ice": s.Appels.ServeursICE(j, hote),
	})
}

// messagesAppel attend les messages de l'autre appareil.
func (s *Serveur) messagesAppel(w http.ResponseWriter, r *http.Request) {
	j, ok := s.jetonAppel(w, r)
	if !ok {
		return
	}
	apres, err := strconv.Atoi(r.URL.Query().Get("apres"))
	if err != nil {
		apres = -1
	}
	envoyer(w, s.Appels.Attendre(r.Context(), j, apres, DelaiAttenteAppel))
}

// posterAppel transmet un message à l'autre appareil.
func (s *Serveur) posterAppel(w http.ResponseWriter, r *http.Request) {
	j, ok := s.jetonAppel(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, appel.TailleMaxMessage+1024)
	var req struct {
		Type    string          `json:"type"`
		Donnees json.RawMessage `json:"donnees"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		erreur(w, http.StatusBadRequest, "Message illisible.")
		return
	}
	if req.Type == "quitte" {
		s.Appels.Quitter(j)
	}
	n, err := s.Appels.Poster(j, req.Type, req.Donnees)
	if err != nil {
		erreur(w, http.StatusBadRequest, "Message refusé.")
		return
	}
	envoyer(w, map[string]int{"n": n})
}

// DemarrerAppels prépare les appels du serveur en ligne et lance le
// relais. Sans relais (port pris…), les appels marchent encore entre
// appareils qui se joignent directement.
func (s *Serveur) DemarrerAppels(donnees string, port int, adresse string) {
	a, err := appel.Nouveau(donnees)
	if err != nil {
		os.Stderr.WriteString("Téléconsultation impossible : " + err.Error() + "\n")
		return
	}
	if err := a.DemarrerRelais(port, adresse); err != nil {
		os.Stderr.WriteString("Relais des appels non démarré : " + err.Error() + "\n")
	}
	s.Appels = a
}
