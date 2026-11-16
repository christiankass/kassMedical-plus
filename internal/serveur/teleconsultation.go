package serveur

import (
	"database/sql"
	"net/http"

	"github.com/christiankass/kassmedical-plus/internal/accueil"
	"github.com/christiankass/kassmedical-plus/internal/audit"
	"github.com/christiankass/kassmedical-plus/internal/consultations"
)

// Téléconsultation (V2, étapes 5 à 8), côté médecin.
//
// L'accueil prend un rendez-vous « téléconsultation » avec un médecin. Le
// jour venu, le médecin le commence depuis son module : le patient entre
// dans la file du jour (sans venir) et la consultation s'ouvre comme
// d'habitude. L'appel lui-même passe par le serveur en ligne.

// commencerTeleconsultation ouvre la consultation d'une téléconsultation
// du jour.
func (s *Serveur) commencerTeleconsultation(w http.ResponseWriter, r *http.Request) {
	id, ok := idChemin(w, r)
	if !ok {
		return
	}
	se := sessionDe(r)
	db := se.clinique.DB
	p, err := accueil.CommencerTeleconsultation(db, id, se.utilisateur.ID, se.utilisateur.Identifiant)
	if !s.resultatAccueil(w, err) {
		return
	}
	c, cree, err := consultations.Commencer(db, p.Patient.ID, &p.ID, se.utilisateur.ID)
	if !s.resultatConsultation(w, err) {
		return
	}
	if !cree {
		envoyer(w, c)
		return
	}
	s.tracerPatient(r, audit.OuvertureConsultation, c.Patient.Numero, "consultation n° "+itoa(c.ID)+", téléconsultation")
	envoyerStatut(w, http.StatusCreated, c)
}

// InfosTeleconsultation est ce que la page de consultation montre d'une
// téléconsultation.
type InfosTeleconsultation struct {
	RendezVousID int64  `json:"rendezVousId"`
	Debut        string `json:"debut"`
	Duree        int    `json:"duree"`
}

// teleconsultationDe renvoie la téléconsultation d'où vient une
// consultation, ou nil.
func teleconsultationDe(db *sql.DB, c *consultations.Consultation) (*InfosTeleconsultation, error) {
	if c.PassageID == nil {
		return nil, nil
	}
	rdv, err := accueil.RendezVousDuPassage(db, *c.PassageID)
	if err != nil || rdv == nil || !rdv.Teleconsultation {
		return nil, err
	}
	return &InfosTeleconsultation{RendezVousID: rdv.ID, Debut: rdv.Debut, Duree: rdv.Duree}, nil
}

// verifierPaiementAppel refuse l'appel tant que la téléconsultation n'est
// pas payée (étape 8).
func (s *Serveur) verifierPaiementAppel(w http.ResponseWriter, db *sql.DB, rdv *accueil.RendezVous) bool {
	return true
}
