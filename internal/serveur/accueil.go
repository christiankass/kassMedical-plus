package serveur

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/christiankass/kassmedical-plus/internal/accueil"
	"github.com/christiankass/kassmedical-plus/internal/audit"
	"github.com/christiankass/kassmedical-plus/internal/caisse"
	"github.com/christiankass/kassmedical-plus/internal/espacepatient"
	"github.com/christiankass/kassmedical-plus/internal/parametres"
)

// Les adresses /api/accueil/... servent le module « rendez-vous » :
// agenda et file d'attente du jour (accueil, infirmiers, médecins).

// references renvoie les listes utiles aux formulaires : médecins,
// services, salles et types de consultation actifs.
func (s *Serveur) references(w http.ResponseWriter, r *http.Request) {
	db := sessionDe(r).clinique.DB
	medecins, err := accueil.Medecins(db)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	tout, err := parametres.Lire(db)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	coord, err := parametres.LireCoordonnees(db)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	rep := map[string]any{
		"medecins":          medecins,
		"services":          actifs(tout.Services, func(x parametres.Service) bool { return x.Actif }),
		"salles":            actifs(tout.Salles, func(x parametres.Salle) bool { return x.Actif }),
		"typesConsultation": actifs(tout.TypesConsultation, func(x parametres.TypeConsultation) bool { return x.Actif }),
		"monnaie":           coord.Monnaie,
		"aujourdhui":        accueil.Aujourdhui(),
		"moiId":             sessionDe(r).utilisateur.ID,
	}
	envoyer(w, rep)
}

func actifs[T any](l []T, garder func(T) bool) []T {
	res := []T{}
	for _, x := range l {
		if garder(x) {
			res = append(res, x)
		}
	}
	return res
}

// ---------- File d'attente ----------

func (s *Serveur) lireFile(w http.ResponseWriter, r *http.Request) {
	jour := r.URL.Query().Get("jour")
	if jour == "" {
		jour = accueil.Aujourdhui()
	}
	f, err := accueil.File(sessionDe(r).clinique.DB, jour)
	if !s.resultatAccueil(w, err) {
		return
	}
	envoyer(w, map[string]any{"jour": jour, "passages": f})
}

func (s *Serveur) enregistrerArrivee(w http.ResponseWriter, r *http.Request) {
	var req accueil.Arrivee
	if !lireJSON(w, r, &req) {
		return
	}
	se := sessionDe(r)
	p, err := accueil.EnregistrerArrivee(se.clinique.DB, req, se.utilisateur.Identifiant)
	if !s.resultatAccueil(w, err) {
		return
	}
	details := "n° " + strconv.Itoa(p.Numero) + " vers " + destination(p.Noms)
	if p.RendezVousID != nil {
		details += ", sur rendez-vous"
	}
	s.tracerPatient(r, audit.ArriveePatient, p.Patient.Numero, details)
	envoyerStatut(w, http.StatusCreated, p)
}

var libellesStatut = map[string]string{
	"attente": "remis en attente", "consultation": "appelé en consultation", "sorti": "sorti", "parti": "reparti sans être vu",
	"annule": "rendez-vous annulé", "absent": "absent au rendez-vous", "prevu": "rendez-vous rétabli",
}

func (s *Serveur) changerStatutPassage(w http.ResponseWriter, r *http.Request) {
	id, ok := idChemin(w, r)
	if !ok {
		return
	}
	var req struct {
		Statut string `json:"statut"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	db := sessionDe(r).clinique.DB
	if !s.resultatAccueil(w, accueil.ChangerStatut(db, id, req.Statut)) {
		return
	}
	p, _ := accueil.LirePassage(db, id)
	s.tracerPatient(r, audit.ModificationFile, p.Patient.Numero, "n° "+strconv.Itoa(p.Numero)+" "+libellesStatut[req.Statut])
	w.WriteHeader(http.StatusNoContent)
}

func (s *Serveur) reorienter(w http.ResponseWriter, r *http.Request) {
	id, ok := idChemin(w, r)
	if !ok {
		return
	}
	var req accueil.Orientation
	if !lireJSON(w, r, &req) {
		return
	}
	db := sessionDe(r).clinique.DB
	if !s.resultatAccueil(w, accueil.Reorienter(db, id, req)) {
		return
	}
	p, _ := accueil.LirePassage(db, id)
	s.tracerPatient(r, audit.ModificationFile, p.Patient.Numero, "n° "+strconv.Itoa(p.Numero)+" réorienté vers "+destination(p.Noms))
	w.WriteHeader(http.StatusNoContent)
}

// ---------- Agenda ----------

func (s *Serveur) lireAgenda(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	jour := q.Get("jour")
	if jour == "" {
		jour = accueil.Aujourdhui()
	}
	var filtre accueil.Orientation
	for _, f := range []struct {
		nom  string
		dest **int64
	}{{"medecinId", &filtre.MedecinID}, {"serviceId", &filtre.ServiceID}, {"salleId", &filtre.SalleID}} {
		if v := q.Get(f.nom); v != "" {
			id, err := strconv.ParseInt(v, 10, 64)
			if err != nil {
				erreur(w, http.StatusBadRequest, "Filtre invalide.")
				return
			}
			*f.dest = &id
		}
	}
	l, err := accueil.Agenda(sessionDe(r).clinique.DB, jour, filtre)
	if !s.resultatAccueil(w, err) {
		return
	}
	envoyer(w, map[string]any{"jour": jour, "rendezVous": l})
}

func (s *Serveur) prendreRendezVous(w http.ResponseWriter, r *http.Request) {
	var req accueil.NouveauRendezVous
	if !lireJSON(w, r, &req) {
		return
	}
	se := sessionDe(r)
	id, err := accueil.PrendreRendezVous(se.clinique.DB, req, se.utilisateur.Identifiant)
	if !s.resultatAccueil(w, err) {
		return
	}
	rdv, _ := accueil.LireRendezVous(se.clinique.DB, id)
	details := "pris pour le " + rdv.Debut + " avec " + destination(rdv.Noms)
	rep := struct {
		*accueil.RendezVous
		SansAccesPatient bool   `json:"sansAccesPatient"`
		Facture          string `json:"facture"` // facture faite pour une téléconsultation
	}{RendezVous: rdv}
	if f := s.facturerTeleconsultation(r, rdv); f != nil {
		rep.Facture = f.Numero
	}
	if rdv.Teleconsultation {
		details += ", en téléconsultation"
		// Le patient rejoint l'appel depuis son espace : sans code
		// d'accès, il ne le pourra pas.
		a, err := espacepatient.LireAcces(se.clinique.DB, rdv.Patient.ID)
		if err != nil {
			erreurInterne(w, err)
			return
		}
		rep.SansAccesPatient = a == nil || !a.Actif
	}
	s.tracerPatient(r, audit.RendezVous, rdv.Patient.Numero, details)
	envoyerStatut(w, http.StatusCreated, rep)
}

func (s *Serveur) changerStatutRendezVous(w http.ResponseWriter, r *http.Request) {
	id, ok := idChemin(w, r)
	if !ok {
		return
	}
	var req struct {
		Statut string `json:"statut"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	se := sessionDe(r)
	if !s.resultatAccueil(w, accueil.ChangerStatutRendezVous(se.clinique.DB, id, req.Statut, se.utilisateur.Identifiant)) {
		return
	}
	rdv, _ := accueil.LireRendezVous(se.clinique.DB, id)
	s.tracerPatient(r, audit.RendezVous, rdv.Patient.Numero, libellesStatut[req.Statut]+" ("+rdv.Debut+")")
	if rdv.Teleconsultation && rdv.Prix > 0 {
		// Téléconsultation annulée : sa facture pas encore payée l'est
		// aussi. Rétablie : elle est refaite.
		switch req.Statut {
		case "annule", "absent":
			p, err := caisse.AnnulerTeleconsultation(se.clinique.DB, id, auteurCaisse(r))
			if err != nil {
				erreurInterne(w, err)
				return
			}
			if p != nil && p.Paye {
				envoyer(w, map[string]string{"avis": "La facture " + p.Numero + " de cette téléconsultation est déjà payée : remboursez le patient à la caisse (annuler la facture)."})
				return
			}
			if p != nil {
				envoyer(w, map[string]string{"avis": "Un paiement Mobile Money de la facture " + p.Numero + " est en cours : vérifiez-le à la caisse avant de l'annuler."})
				return
			}
		case "prevu":
			s.facturerTeleconsultation(r, rdv)
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---------- Outils ----------

func (s *Serveur) resultatAccueil(w http.ResponseWriter, err error) bool {
	if errors.Is(err, accueil.ErrIntrouvable) {
		erreur(w, http.StatusNotFound, "Cet élément n'existe pas.")
		return false
	}
	return s.resultat(w, err)
}

// destination résume une orientation pour le journal : « Dr X, Médecine ».
func destination(n accueil.Noms) string {
	d := ""
	for _, v := range []string{n.Medecin, n.Service, n.Salle} {
		if v == "" {
			continue
		}
		if d != "" {
			d += ", "
		}
		d += v
	}
	return d
}
