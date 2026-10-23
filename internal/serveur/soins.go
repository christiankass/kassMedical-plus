package serveur

import (
	"net/http"
	"strings"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/audit"
	"github.com/christiankass/kassmedical-plus/internal/hospitalisation"
	"github.com/christiankass/kassmedical-plus/internal/parametres"
	"github.com/christiankass/kassmedical-plus/internal/roles"
)

// Les adresses /api/hospitalisation/... du suivi d'un séjour (étape 13).
// Le médecin prescrit le traitement et rédige le compte rendu
// opératoire ; médecins et infirmiers notent les prises et tiennent le
// dossier de soins.

// Les noms des soignants (prescrit par, donné par…) sont leurs noms complets,
// lisibles par les collègues ; le journal garde l'identifiant.

// medecinSeul refuse l'action à qui n'est pas médecin.
func medecinSeul(w http.ResponseWriter, r *http.Request, message string) bool {
	if sessionDe(r).utilisateur.Role != roles.Medecin {
		erreur(w, http.StatusForbidden, message)
		return false
	}
	return true
}

// dossierSejour renvoie tout le suivi d'un séjour : traitement avec les
// prises du jour demandé (?jour=AAAA-MM-JJ), dossier de soins, courbes,
// comptes rendus opératoires et frais.
func (s *Serveur) dossierSejour(w http.ResponseWriter, r *http.Request) {
	id, ok := idChemin(w, r)
	if !ok {
		return
	}
	se := sessionDe(r)
	db := se.clinique.DB
	x, err := hospitalisation.LireSejour(db, id)
	if !s.resultatHospitalisation(w, err) {
		return
	}
	jour := r.URL.Query().Get("jour")
	if _, err := time.Parse(time.DateOnly, jour); err != nil {
		jour = hospitalisation.Aujourdhui()
	}
	rep := map[string]any{
		"sejour":      x,
		"jour":        jour,
		"aujourdhui":  hospitalisation.Aujourdhui(),
		"medecin":     se.utilisateur.Role == roles.Medecin,
		"moiId":       se.utilisateur.ID,
		"voies":       hospitalisation.Voies,
		"anesthesies": hospitalisation.Anesthesies,
	}
	charger := func(cle string, f func() (any, error)) bool {
		v, err := f()
		if err != nil {
			erreurInterne(w, err)
			return false
		}
		rep[cle] = v
		return true
	}
	if !charger("parcours", func() (any, error) { return hospitalisation.Parcours(db, id) }) ||
		!charger("traitement", func() (any, error) { return hospitalisation.Traitement(db, id, jour) }) ||
		!charger("observations", func() (any, error) { return hospitalisation.Observations(db, id) }) ||
		!charger("constantes", func() (any, error) { return hospitalisation.ConstantesDuSejour(db, x) }) ||
		!charger("comptesRendus", func() (any, error) { return hospitalisation.ComptesRendus(db, id) }) ||
		!charger("modeles", func() (any, error) { return hospitalisation.Modeles(db) }) ||
		!charger("medecins", func() (any, error) { return hospitalisation.Medecins(db) }) ||
		!charger("frais", func() (any, error) { return hospitalisation.FraisSejour(db, id) }) ||
		!charger("monnaie", func() (any, error) { c, err := parametres.LireCoordonnees(db); return c.Monnaie, err }) {
		return
	}
	envoyer(w, rep)
}

// sejourPourJournal renvoie le numéro du patient et du séjour.
func sejourPourJournal(r *http.Request, id int64) (patient, sejour string) {
	if x, err := hospitalisation.LireSejour(sessionDe(r).clinique.DB, id); err == nil {
		return x.Patient.Numero, x.Numero
	}
	return "", ""
}

func (s *Serveur) prescrire(w http.ResponseWriter, r *http.Request) {
	if !medecinSeul(w, r, "Seul un médecin peut prescrire le traitement.") {
		return
	}
	id, ok := idChemin(w, r)
	if !ok {
		return
	}
	var req hospitalisation.NouvellePrescription
	if !lireJSON(w, r, &req) {
		return
	}
	se := sessionDe(r)
	p, err := hospitalisation.Prescrire(se.clinique.DB, id, req, se.utilisateur.NomComplet)
	if !s.resultatHospitalisation(w, err) {
		return
	}
	patient, sejour := sejourPourJournal(r, id)
	s.tracerPatient(r, audit.PrescriptionSejour, patient, sejour+" : "+p.Medicament+", "+p.Dose+" à "+strings.Join(p.Horaires, ", "))
	envoyerStatut(w, http.StatusCreated, p)
}

func (s *Serveur) arreterTraitement(w http.ResponseWriter, r *http.Request) {
	if !medecinSeul(w, r, "Seul un médecin peut arrêter un traitement.") {
		return
	}
	id, ok := idChemin(w, r)
	if !ok {
		return
	}
	se := sessionDe(r)
	p, err := hospitalisation.Arreter(se.clinique.DB, id, se.utilisateur.NomComplet)
	if !s.resultatHospitalisation(w, err) {
		return
	}
	patient, sejour := sejourPourJournal(r, p.SejourID)
	s.tracerPatient(r, audit.ArretTraitement, patient, sejour+" : "+p.Medicament)
	envoyer(w, p)
}

func (s *Serveur) noterPrise(w http.ResponseWriter, r *http.Request) {
	id, ok := idChemin(w, r)
	if !ok {
		return
	}
	var req struct {
		Jour   string `json:"jour"`
		Heure  string `json:"heure"`
		Statut string `json:"statut"`
		Note   string `json:"note"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	se := sessionDe(r)
	p, err := hospitalisation.NoterPrise(se.clinique.DB, id, req.Jour, req.Heure, req.Statut, req.Note, se.utilisateur.NomComplet)
	if !s.resultatHospitalisation(w, err) {
		return
	}
	patient, sejour := sejourPourJournal(r, p.SejourID)
	details := sejour + " : " + p.Medicament + " du " + req.Jour + " à " + req.Heure + ", " +
		strings.ToLower(hospitalisation.StatutsPrise[req.Statut])
	if n := strings.TrimSpace(req.Note); n != "" {
		details += " (" + n + ")"
	}
	s.tracerPatient(r, audit.PriseMedicament, patient, details)
	envoyer(w, p)
}

func (s *Serveur) observer(w http.ResponseWriter, r *http.Request) {
	id, ok := idChemin(w, r)
	if !ok {
		return
	}
	var req hospitalisation.NouvelleObservation
	if !lireJSON(w, r, &req) {
		return
	}
	se := sessionDe(r)
	o, err := hospitalisation.Observer(se.clinique.DB, id, req, se.utilisateur.NomComplet, string(se.utilisateur.Role))
	if !s.resultatHospitalisation(w, err) {
		return
	}
	patient, sejour := sejourPourJournal(r, id)
	var quoi []string
	if o.Observation != "" {
		quoi = append(quoi, "observation")
	}
	if o.Soins != "" {
		quoi = append(quoi, "soins réalisés")
	}
	if o.Constantes != nil {
		quoi = append(quoi, "constantes")
	}
	s.tracerPatient(r, audit.ObservationSoins, patient, sejour+" : "+strings.Join(quoi, ", "))
	envoyerStatut(w, http.StatusCreated, o)
}

// enregistrerCompteRendu crée un compte rendu (POST sur le séjour) ou le
// corrige (PUT sur le compte rendu).
func (s *Serveur) enregistrerCompteRendu(w http.ResponseWriter, r *http.Request) {
	if !medecinSeul(w, r, "Seul un médecin peut rédiger le compte rendu opératoire.") {
		return
	}
	id, ok := idChemin(w, r)
	if !ok {
		return
	}
	var req hospitalisation.CompteRendu
	if !lireJSON(w, r, &req) {
		return
	}
	sejourID, crID := id, int64(0)
	if r.Method == http.MethodPut {
		sejourID, crID = 0, id
	}
	se := sessionDe(r)
	c, err := hospitalisation.EnregistrerCompteRendu(se.clinique.DB, sejourID, crID, req, se.utilisateur.NomComplet)
	if !s.resultatHospitalisation(w, err) {
		return
	}
	patient, sejour := sejourPourJournal(r, c.SejourID)
	quoi := "rédigé"
	if crID != 0 {
		quoi = "corrigé"
	}
	s.tracerPatient(r, audit.CompteRenduOperatoire, patient, sejour+" : "+c.Acte+" du "+c.DateOperation+", "+quoi)
	if crID == 0 {
		envoyerStatut(w, http.StatusCreated, c)
		return
	}
	envoyer(w, c)
}

func (s *Serveur) enregistrerModeleOperatoire(w http.ResponseWriter, r *http.Request) {
	if !medecinSeul(w, r, "Seul un médecin peut enregistrer un modèle de compte rendu.") {
		return
	}
	var req hospitalisation.Modele
	if !lireJSON(w, r, &req) {
		return
	}
	se := sessionDe(r)
	m, err := hospitalisation.EnregistrerModele(se.clinique.DB, req, se.utilisateur.NomComplet)
	if !s.resultatHospitalisation(w, err) {
		return
	}
	audit.Enregistrer(se.clinique.DB, audit.Entree{UtilisateurID: &se.utilisateur.ID, Identifiant: se.utilisateur.Identifiant,
		Action: audit.ModeleOperatoire, Cible: "modèle " + m.Nom, Details: m.Acte, AdresseIP: ip(r)})
	envoyer(w, m)
}

// lireCompteRendu renvoie un compte rendu opératoire avec son séjour et
// l'en-tête de la clinique, pour l'impression.
func (s *Serveur) lireCompteRendu(w http.ResponseWriter, r *http.Request) {
	id, ok := idChemin(w, r)
	if !ok {
		return
	}
	db := sessionDe(r).clinique.DB
	c, err := hospitalisation.LireCompteRendu(db, id)
	if !s.resultatHospitalisation(w, err) {
		return
	}
	x, err := hospitalisation.LireSejour(db, c.SejourID)
	if !s.resultatHospitalisation(w, err) {
		return
	}
	coord, err := parametres.LireCoordonnees(db)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	envoyer(w, map[string]any{"compteRendu": c, "sejour": x, "clinique": coord})
}
