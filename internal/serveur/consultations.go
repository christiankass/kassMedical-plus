package serveur

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/accueil"
	"github.com/christiankass/kassmedical-plus/internal/audit"
	"github.com/christiankass/kassmedical-plus/internal/consultations"
	"github.com/christiankass/kassmedical-plus/internal/patients"
	"github.com/christiankass/kassmedical-plus/internal/pharmacie"
)

// Les adresses /api/consultations/... servent le module « consultations »,
// réservé aux médecins. Un médecin lit les consultations de ses
// confrères mais n'écrit que dans les siennes.

// tableauConsultations renvoie la page d'accueil du module : les patients
// qui attendent ce médecin, ses consultations ouvertes ou clôturées
// aujourd'hui et les avis que des confrères lui demandent.
func (s *Serveur) tableauConsultations(w http.ResponseWriter, r *http.Request) {
	se := sessionDe(r)
	db := se.clinique.DB
	moi := se.utilisateur.ID
	file, err := accueil.File(db, accueil.Aujourdhui())
	if err != nil {
		erreurInterne(w, err)
		return
	}
	aVoir := []accueil.Passage{}
	for _, p := range file {
		if (p.Statut == "attente" || p.Statut == "consultation") && (p.MedecinID == nil || *p.MedecinID == moi) {
			aVoir = append(aVoir, p)
		}
	}
	liste, err := consultations.DuMedecin(db, moi, consultations.DebutDuJour())
	if err != nil {
		erreurInterne(w, err)
		return
	}
	avis, err := consultations.AvisRecus(db, moi)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	tele, err := accueil.TeleconsultationsDuJour(db, moi)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	if se.distance {
		// Depuis chez lui, le médecin ne voit que ses téléconsultations.
		aVoir, avis = []accueil.Passage{}, []consultations.Avis{}
		filtre := make([]consultations.Resume, 0, len(liste))
		for _, c := range liste {
			if oui, _ := medecinPeutVoir(db, "consultation", c.ID, moi); oui {
				filtre = append(filtre, c)
			}
		}
		liste = filtre
	}
	envoyer(w, map[string]any{"aVoir": aVoir, "consultations": liste, "avis": avis, "teleconsultations": tele})
}

func (s *Serveur) referencesConsultation(w http.ResponseWriter, r *http.Request) {
	se := sessionDe(r)
	medecins, err := accueil.Medecins(se.clinique.DB)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	confreres := []accueil.Personne{}
	for _, m := range medecins {
		if m.ID != se.utilisateur.ID {
			confreres = append(confreres, m)
		}
	}
	examens, err := consultations.CatalogueExamens(se.clinique.DB)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	envoyer(w, map[string]any{"examens": examens, "confreres": confreres, "moiId": se.utilisateur.ID})
}

func (s *Serveur) chercherCIM10(w http.ResponseWriter, r *http.Request) {
	envoyer(w, consultations.ChercherCIM10(r.URL.Query().Get("q"), 20))
}

func (s *Serveur) commencerConsultation(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PatientID int64  `json:"patientId"`
		PassageID *int64 `json:"passageId"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	se := sessionDe(r)
	c, cree, err := consultations.Commencer(se.clinique.DB, req.PatientID, req.PassageID, se.utilisateur.ID)
	if !s.resultatConsultation(w, err) {
		return
	}
	if !cree {
		envoyer(w, c)
		return
	}
	details := "consultation n° " + itoa(c.ID)
	if req.PassageID != nil {
		details += ", depuis la file d'attente"
	}
	s.tracerPatient(r, audit.OuvertureConsultation, c.Patient.Numero, details)
	envoyerStatut(w, http.StatusCreated, c)
}

// lireConsultation renvoie la consultation et ce qu'il faut savoir du
// patient pour la mener : allergies, antécédents, dernières constantes.
func (s *Serveur) lireConsultation(w http.ResponseWriter, r *http.Request) {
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
	infos, err := patients.LireInfosMedicales(db, c.Patient.ID)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	toutes, err := patients.Allergies(db, c.Patient.ID)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	allergies := []patients.Allergie{}
	for _, a := range toutes {
		if a.Actif {
			allergies = append(allergies, a)
		}
	}
	constantes, err := patients.HistoriqueConstantes(db, c.Patient.ID, c.Patient.Age)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	// Une consultation clôturée montre les constantes de ce jour-là (les
	// dernières prises avant sa clôture), pas celles d'aujourd'hui.
	var dernieres *patients.Constantes
	for k := len(constantes) - 1; k >= 0; k-- {
		if c.ClotureLe == nil || constantes[k].PriseLe <= *c.ClotureLe {
			dernieres = &constantes[k]
			break
		}
	}
	if c.MedecinID != se.utilisateur.ID {
		s.tracerPatient(r, audit.OuvertureConsultation, c.Patient.Numero, "lecture de la consultation n° "+itoa(c.ID)+" de "+c.Medecin)
	}
	ordonnance, err := pharmacie.OrdonnanceDeConsultation(db, c.ID)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	tele, err := teleconsultationDe(db, c)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	envoyer(w, map[string]any{
		"teleconsultation": tele,
		"consultation":     c,
		"ordonnance":       ordonnance,
		"modifiable":       c.MedecinID == se.utilisateur.ID && c.Statut == "ouverte",
		"auteur":           c.MedecinID == se.utilisateur.ID,
		"contexte":         map[string]any{"infos": infos, "allergies": allergies, "constantes": dernieres},
	})
}

func (s *Serveur) enregistrerConsultation(w http.ResponseWriter, r *http.Request) {
	id, ok := idChemin(w, r)
	if !ok {
		return
	}
	var req consultations.Sections
	if !lireJSON(w, r, &req) {
		return
	}
	se := sessionDe(r)
	if !s.resultatConsultation(w, consultations.Enregistrer(se.clinique.DB, id, se.utilisateur.ID, req)) {
		return
	}
	s.tracerEcriture(r, id)
	w.WriteHeader(http.StatusNoContent)
}

// tracerEcriture note dans le journal qu'un médecin écrit dans une
// consultation. La page enregistre toute seule à chaque pause de frappe :
// une seule ligne par quart d'heure suffit à savoir qui a écrit et quand.
func (s *Serveur) tracerEcriture(r *http.Request, id int64) {
	se := sessionDe(r)
	details := "consultation n° " + itoa(id)
	depuis := time.Now().Add(-15 * time.Minute).UTC().Format(time.RFC3339)
	var n int
	err := se.clinique.DB.QueryRow(`SELECT count(*) FROM journal_audit WHERE action = ? AND identifiant = ?
		AND details = ? AND horodatage >= ?`, audit.ModificationConsultation, se.utilisateur.Identifiant, details, depuis).Scan(&n)
	if err == nil && n > 0 {
		return
	}
	s.tracerPatient(r, audit.ModificationConsultation, s.numeroConsultation(r, id), details)
}

func (s *Serveur) definirDiagnostics(w http.ResponseWriter, r *http.Request) {
	id, ok := idChemin(w, r)
	if !ok {
		return
	}
	var req []consultations.Diagnostic
	if !lireJSON(w, r, &req) {
		return
	}
	se := sessionDe(r)
	if !s.resultatConsultation(w, consultations.DefinirDiagnostics(se.clinique.DB, id, se.utilisateur.ID, req)) {
		return
	}
	noms := []string{}
	for _, d := range req {
		if d.Code != "" {
			noms = append(noms, strings.ToUpper(strings.TrimSpace(d.Code)))
		} else {
			noms = append(noms, "texte libre")
		}
	}
	s.tracerPatient(r, audit.ModificationConsultation, s.numeroConsultation(r, id),
		"consultation n° "+itoa(id)+", diagnostics : "+strings.Join(noms, ", "))
	c, _ := consultations.Lire(se.clinique.DB, id)
	envoyer(w, c.Diagnostics)
}

func (s *Serveur) demanderExamen(w http.ResponseWriter, r *http.Request) {
	id, ok := idChemin(w, r)
	if !ok {
		return
	}
	var req consultations.NouvelleDemande
	if !lireJSON(w, r, &req) {
		return
	}
	se := sessionDe(r)
	e, err := consultations.DemanderExamen(se.clinique.DB, id, se.utilisateur.ID, req, se.utilisateur.Identifiant)
	if !s.resultatConsultation(w, err) {
		return
	}
	details := e.Libelle
	if e.Urgent {
		details += " (urgent)"
	}
	s.tracerPatient(r, audit.DemandeExamen, s.numeroConsultation(r, id), details)
	envoyerStatut(w, http.StatusCreated, e)
}

func (s *Serveur) annulerExamen(w http.ResponseWriter, r *http.Request) {
	id, ok := idChemin(w, r)
	if !ok {
		return
	}
	eid, ok := idChemin2(w, r, "eid")
	if !ok {
		return
	}
	se := sessionDe(r)
	e, err := consultations.AnnulerExamen(se.clinique.DB, id, se.utilisateur.ID, eid)
	if !s.resultatConsultation(w, err) {
		return
	}
	s.tracerPatient(r, audit.DemandeExamen, s.numeroConsultation(r, id), "annulé : "+e.Libelle)
	envoyer(w, e)
}

func (s *Serveur) demanderAvis(w http.ResponseWriter, r *http.Request) {
	id, ok := idChemin(w, r)
	if !ok {
		return
	}
	var req struct {
		MedecinID int64  `json:"medecinId"`
		Question  string `json:"question"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	se := sessionDe(r)
	a, err := consultations.DemanderAvis(se.clinique.DB, id, se.utilisateur.ID, req.MedecinID, req.Question)
	if !s.resultatConsultation(w, err) {
		return
	}
	s.tracerPatient(r, audit.DemandeAvis, a.Patient.Numero, "avis demandé à "+a.Medecin+" (consultation n° "+itoa(id)+")")
	envoyerStatut(w, http.StatusCreated, a)
}

func (s *Serveur) repondreAvis(w http.ResponseWriter, r *http.Request) {
	id, ok := idChemin(w, r)
	if !ok {
		return
	}
	var req struct {
		Reponse string `json:"reponse"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	se := sessionDe(r)
	a, err := consultations.RepondreAvis(se.clinique.DB, id, se.utilisateur.ID, req.Reponse)
	if !s.resultatConsultation(w, err) {
		return
	}
	s.tracerPatient(r, audit.ReponseAvis, a.Patient.Numero, "réponse à "+a.Demandeur+" (consultation n° "+itoa(a.ConsultationID)+")")
	envoyer(w, a)
}

func (s *Serveur) cloturerConsultation(w http.ResponseWriter, r *http.Request) {
	id, ok := idChemin(w, r)
	if !ok {
		return
	}
	var req struct {
		Sortir bool `json:"sortir"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	se := sessionDe(r)
	if !s.resultatConsultation(w, consultations.Cloturer(se.clinique.DB, id, se.utilisateur.ID, req.Sortir)) {
		return
	}
	details := "consultation n° " + itoa(id)
	if req.Sortir {
		details += ", patient sorti de la file"
	}
	s.tracerPatient(r, audit.ClotureConsultation, s.numeroConsultation(r, id), details)
	c, _ := consultations.Lire(se.clinique.DB, id)
	if c != nil && !s.EnLigne && s.EnvoiImmediat {
		// Téléconsultation : le patient attend son ordonnance chez lui. La
		// copie part tout de suite vers le serveur en ligne, sans attendre
		// le passage suivant.
		if t, _ := teleconsultationDe(se.clinique.DB, c); t != nil {
			code := se.clinique.Code
			go func() {
				ctx, annuler := context.WithTimeout(context.Background(), 2*time.Minute)
				defer annuler()
				if err := s.synchroniserClinique(ctx, code); err != nil {
					log.Printf("envoi après la téléconsultation : %v", err)
				}
			}()
		}
	}
	envoyer(w, c)
}

// ---------- Outils ----------

func (s *Serveur) resultatConsultation(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, consultations.ErrIntrouvable):
		erreur(w, http.StatusNotFound, "Cet élément n'existe pas.")
		return false
	case errors.Is(err, consultations.ErrPasAuteur):
		erreur(w, http.StatusForbidden, "Seul le médecin qui a ouvert cette consultation peut la modifier.")
		return false
	}
	return s.resultat(w, err)
}

// numeroConsultation renvoie le numéro de dossier du patient d'une
// consultation, pour le journal.
func (s *Serveur) numeroConsultation(r *http.Request, id int64) string {
	var numero string
	err := sessionDe(r).clinique.DB.QueryRow(`SELECT p.numero FROM consultations c JOIN patients p ON p.id = c.patient_id
		WHERE c.id = ?`, id).Scan(&numero)
	if err != nil {
		return "consultation:" + itoa(id)
	}
	return numero
}
