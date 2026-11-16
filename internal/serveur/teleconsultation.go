package serveur

import (
	"database/sql"
	"fmt"
	"log"
	"net/http"

	"github.com/christiankass/kassmedical-plus/internal/accueil"
	"github.com/christiankass/kassmedical-plus/internal/audit"
	"github.com/christiankass/kassmedical-plus/internal/caisse"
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
	// Paiement : nil quand il n'y a rien à payer.
	Paiement *caisse.PaiementTeleconsultation `json:"paiement"`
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
	p, err := caisse.EtatTeleconsultation(db, rdv.ID, rdv.Prix)
	if err != nil {
		return nil, err
	}
	return &InfosTeleconsultation{RendezVousID: rdv.ID, Debut: rdv.Debut, Duree: rdv.Duree, Paiement: p}, nil
}

// verifierPaiementAppel refuse l'appel tant que la téléconsultation n'est
// pas payée (étape 8).
func (s *Serveur) verifierPaiementAppel(w http.ResponseWriter, db *sql.DB, rdv *accueil.RendezVous) bool {
	p, err := caisse.EtatTeleconsultation(db, rdv.ID, rdv.Prix)
	if err != nil {
		erreurInterne(w, err)
		return false
	}
	if p != nil && !p.Paye {
		envoyerStatut(w, http.StatusPaymentRequired, map[string]any{
			"erreur":   "Payez d'abord la téléconsultation (onglet Factures, ou à la caisse). L'appel s'ouvrira ensuite.",
			"paiement": p,
		})
		return false
	}
	return true
}

// facturerTeleconsultation fait la facture d'une téléconsultation qui
// vient d'être prise (ou rétablie), pour qu'elle soit payée avant l'appel.
func (s *Serveur) facturerTeleconsultation(r *http.Request, rdv *accueil.RendezVous) *caisse.Facture {
	if !rdv.Teleconsultation || rdv.Prix <= 0 {
		return nil
	}
	se := sessionDe(r)
	f, err := caisse.FacturerTeleconsultation(se.clinique.DB, rdv.ID, auteurCaisse(r))
	if err != nil {
		log.Printf("facture de la téléconsultation %d : %v", rdv.ID, err)
		return nil
	}
	if f != nil {
		s.tracerCaisse(r, audit.CreationFacture, f.Numero, fmt.Sprintf("%s, téléconsultation du %s, total %d", nomFacture(f), rdv.Debut, f.Total))
	}
	return f
}
