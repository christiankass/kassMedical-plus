package serveur

import (
	"errors"
	"net/http"
	"strings"

	"github.com/christiankass/kassmedical-plus/internal/audit"
	"github.com/christiankass/kassmedical-plus/internal/hospitalisation"
	"github.com/christiankass/kassmedical-plus/internal/roles"
)

// Les adresses /api/hospitalisation/... servent le module
// « hospitalisation » (médecins et infirmiers). Admettre, transférer et
// faire sortir un patient sont réservés aux médecins ; les infirmiers
// remettent les lits nettoyés « libres » et réservent des lits.

// carteLits renvoie la carte des lits, les séjours terminés récents et
// les listes utiles aux formulaires.
func (s *Serveur) carteLits(w http.ResponseWriter, r *http.Request) {
	se := sessionDe(r)
	db := se.clinique.DB
	lits, err := hospitalisation.Carte(db)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	termines, err := hospitalisation.SejoursTermines(db, 30)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	medecins, err := hospitalisation.Medecins(db)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	modes := []map[string]string{}
	for _, m := range hospitalisation.ModesSortie {
		modes = append(modes, map[string]string{"valeur": m, "libelle": hospitalisation.LibellesSortie[m]})
	}
	envoyer(w, map[string]any{
		"lits":        lits,
		"termines":    termines,
		"medecins":    medecins,
		"modesSortie": modes,
		"medecin":     se.utilisateur.Role == roles.Medecin,
		"moiId":       se.utilisateur.ID,
	})
}

// reserveAuxMedecins refuse l'action à qui n'est pas médecin.
func reserveAuxMedecins(w http.ResponseWriter, r *http.Request) bool {
	if sessionDe(r).utilisateur.Role != roles.Medecin {
		erreur(w, http.StatusForbidden, "Seul un médecin peut admettre, transférer ou faire sortir un patient.")
		return false
	}
	return true
}

func (s *Serveur) admettre(w http.ResponseWriter, r *http.Request) {
	if !reserveAuxMedecins(w, r) {
		return
	}
	var req hospitalisation.Admission
	if !lireJSON(w, r, &req) {
		return
	}
	se := sessionDe(r)
	x, err := hospitalisation.Admettre(se.clinique.DB, req, se.utilisateur.Identifiant)
	if !s.resultatHospitalisation(w, err) {
		return
	}
	s.tracerPatient(r, audit.Admission, x.Patient.Numero, x.Numero+", lit "+x.Lit+" ("+x.Service+") : "+x.Motif)
	envoyerStatut(w, http.StatusCreated, x)
}

func (s *Serveur) lireSejour(w http.ResponseWriter, r *http.Request) {
	id, ok := idChemin(w, r)
	if !ok {
		return
	}
	db := sessionDe(r).clinique.DB
	x, err := hospitalisation.LireSejour(db, id)
	if !s.resultatHospitalisation(w, err) {
		return
	}
	p, err := hospitalisation.Parcours(db, id)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	envoyer(w, map[string]any{"sejour": x, "parcours": p})
}

func (s *Serveur) transferer(w http.ResponseWriter, r *http.Request) {
	if !reserveAuxMedecins(w, r) {
		return
	}
	id, ok := idChemin(w, r)
	if !ok {
		return
	}
	var req struct {
		LitID int64  `json:"litId"`
		Motif string `json:"motif"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	se := sessionDe(r)
	avant, err := hospitalisation.LireSejour(se.clinique.DB, id)
	if !s.resultatHospitalisation(w, err) {
		return
	}
	x, err := hospitalisation.Transferer(se.clinique.DB, id, req.LitID, req.Motif, se.utilisateur.Identifiant)
	if !s.resultatHospitalisation(w, err) {
		return
	}
	details := x.Numero + ", du lit " + avant.Lit + " au lit " + x.Lit + " (" + x.Service + ")"
	if m := strings.TrimSpace(req.Motif); m != "" {
		details += " : " + m
	}
	s.tracerPatient(r, audit.Transfert, x.Patient.Numero, details)
	envoyer(w, x)
}

func (s *Serveur) sortieSejour(w http.ResponseWriter, r *http.Request) {
	if !reserveAuxMedecins(w, r) {
		return
	}
	id, ok := idChemin(w, r)
	if !ok {
		return
	}
	var req struct {
		Mode string `json:"mode"`
		Note string `json:"note"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	se := sessionDe(r)
	x, err := hospitalisation.Sortie(se.clinique.DB, id, req.Mode, req.Note, se.utilisateur.Identifiant)
	if !s.resultatHospitalisation(w, err) {
		return
	}
	s.tracerPatient(r, audit.SortieHospitalisation, x.Patient.Numero,
		x.Numero+", lit "+x.Lit+" : "+hospitalisation.LibellesSortie[x.ModeSortie])
	envoyer(w, x)
}

var libellesEtatLit = map[string]string{"libre": "remis libre", "reserve": "réservé", "nettoyage": "mis en nettoyage"}

func (s *Serveur) changerStatutLit(w http.ResponseWriter, r *http.Request) {
	id, ok := idChemin(w, r)
	if !ok {
		return
	}
	var req struct {
		Statut string `json:"statut"`
		Note   string `json:"note"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	l, err := hospitalisation.ChangerStatutLit(sessionDe(r).clinique.DB, id, req.Statut, req.Note)
	if !s.resultatHospitalisation(w, err) {
		return
	}
	details := libellesEtatLit[l.Statut]
	if l.Note != "" {
		details += " : " + l.Note
	}
	se := sessionDe(r)
	audit.Enregistrer(se.clinique.DB, audit.Entree{UtilisateurID: &se.utilisateur.ID, Identifiant: se.utilisateur.Identifiant,
		Action: audit.EtatLit, Cible: "lit " + l.Nom, Details: details, AdresseIP: ip(r)})
	envoyer(w, l)
}

func (s *Serveur) resultatHospitalisation(w http.ResponseWriter, err error) bool {
	if errors.Is(err, hospitalisation.ErrIntrouvable) {
		erreur(w, http.StatusNotFound, "Cet élément n'existe pas.")
		return false
	}
	return s.resultat(w, err)
}
