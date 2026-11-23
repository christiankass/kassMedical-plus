package serveur

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/accueil"
	"github.com/christiankass/kassmedical-plus/internal/audit"
	"github.com/christiankass/kassmedical-plus/internal/consultations"
	"github.com/christiankass/kassmedical-plus/internal/parametres"
	"github.com/christiankass/kassmedical-plus/internal/patients"
	"github.com/christiankass/kassmedical-plus/internal/roles"
	"github.com/christiankass/kassmedical-plus/internal/synchro"
)

// Les adresses /api/patients/... sont réservées au module « patients »
// (accueil, infirmiers, médecins). La partie médicale du dossier
// (antécédents, allergies, constantes, documents joints) n'est envoyée
// qu'aux soignants : le secrétariat ne la reçoit jamais.

// Droits dit ce que l'utilisateur peut faire dans un dossier.
type Droits struct {
	VoitMedical      bool `json:"voitMedical"`
	ModifieMedical   bool `json:"modifieMedical"`
	SaisitConstantes bool `json:"saisitConstantes"`
}

func droitsDe(r roles.Role) Droits {
	return Droits{roles.VoitMedical(r), roles.ModifieMedical(r), roles.SaisitConstantes(r)}
}

func (s *Serveur) chercherPatients(w http.ResponseWriter, r *http.Request) {
	res, err := patients.Chercher(sessionDe(r).clinique.DB, r.URL.Query().Get("q"), r.URL.Query().Get("inactifs") == "1")
	if err != nil {
		erreurInterne(w, err)
		return
	}
	envoyer(w, res)
}

func (s *Serveur) creerPatient(w http.ResponseWriter, r *http.Request) {
	var req struct {
		patients.Identite
		Forcer bool `json:"forcer"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	se := sessionDe(r)
	p, err := patients.Creer(se.clinique.DB, req.Identite, se.utilisateur.Identifiant, req.Forcer)
	var doublons *patients.ErrDoublons
	if errors.As(err, &doublons) {
		envoyerStatut(w, http.StatusConflict, map[string]any{
			"erreur":   "Ce patient est peut-être déjà enregistré. Vérifiez la liste avant de créer un nouveau dossier.",
			"doublons": doublons.Doublons,
		})
		return
	}
	if !s.resultatPatient(w, err) {
		return
	}
	details := ""
	if req.Forcer {
		details = "créé malgré un doublon possible"
	}
	s.tracerPatient(r, audit.CreationPatient, p.Numero, details)
	envoyerStatut(w, http.StatusCreated, map[string]any{"id": p.ID, "numero": p.Numero})
}

func (s *Serveur) lirePatient(w http.ResponseWriter, r *http.Request) {
	id, ok := idPatient(w, r)
	if !ok {
		return
	}
	se := sessionDe(r)
	db := se.clinique.DB
	p, err := patients.Lire(db, id)
	if !s.resultatPatient(w, err) {
		return
	}
	pec, err := patients.PrisesEnCharge(db, id)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	tout, err := parametres.Lire(db)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	organismes := []parametres.Organisme{}
	for _, o := range tout.Organismes {
		if o.Actif {
			organismes = append(organismes, o)
		}
	}
	prochains, err := accueil.ProchainsRendezVous(db, id)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	droits := droitsDe(se.utilisateur.Role)
	rep := map[string]any{
		"patient":        p,
		"nomComplet":     p.NomComplet(),
		"age":            p.Age(time.Now()),
		"prisesEnCharge": pec,
		"organismes":     organismes,
		"rendezVous":     prochains,
		"droits":         droits,
		"listes": map[string]any{
			"etatsCivils":     patients.EtatsCivils,
			"groupesSanguins": patients.GroupesSanguins,
			"electrophoreses": patients.Electrophoreses,
		},
	}
	if droits.VoitMedical {
		infos, err := patients.LireInfosMedicales(db, id)
		if err != nil {
			erreurInterne(w, err)
			return
		}
		allergies, err := patients.Allergies(db, id)
		if err != nil {
			erreurInterne(w, err)
			return
		}
		constantes, err := patients.HistoriqueConstantes(db, id, p.Age(time.Now()))
		if err != nil {
			erreurInterne(w, err)
			return
		}
		docs, err := patients.Documents(db, id)
		if err != nil {
			erreurInterne(w, err)
			return
		}
		cons, err := consultations.DuPatient(db, id)
		if err != nil {
			erreurInterne(w, err)
			return
		}
		// Ce que les autres sites du groupe ont écrit pour ce dossier.
		groupe, err := synchro.DossierDuGroupe(db, p.Numero)
		if err != nil {
			erreurInterne(w, err)
			return
		}
		rep["medical"] = map[string]any{"infos": infos, "allergies": allergies, "constantes": constantes, "documents": docs,
			"consultations": cons, "groupe": groupe}
	}
	rep["origine"] = synchro.SiteDOrigine(db, p.Numero)
	s.tracerPatient(r, audit.OuvertureDossier, p.Numero, "")
	envoyer(w, rep)
}

func (s *Serveur) modifierPatient(w http.ResponseWriter, r *http.Request) {
	id, ok := idPatient(w, r)
	if !ok {
		return
	}
	var req patients.Identite
	if !lireJSON(w, r, &req) {
		return
	}
	if !s.resultatPatient(w, patients.Modifier(sessionDe(r).clinique.DB, id, req)) {
		return
	}
	s.tracerPatient(r, audit.ModificationPatient, s.numero(r, id), "identité")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Serveur) activerPatient(w http.ResponseWriter, r *http.Request) {
	id, ok := idPatient(w, r)
	if !ok {
		return
	}
	var req struct {
		Actif bool `json:"actif"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	if !s.resultatPatient(w, patients.DefinirActif(sessionDe(r).clinique.DB, id, req.Actif)) {
		return
	}
	etat := "dossier réactivé"
	if !req.Actif {
		etat = "dossier désactivé"
	}
	s.tracerPatient(r, audit.ModificationPatient, s.numero(r, id), etat)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Serveur) changerPriseEnCharge(w http.ResponseWriter, r *http.Request) {
	id, ok := idPatient(w, r)
	if !ok {
		return
	}
	var req struct {
		OrganismeID *int64 `json:"organismeId"`
		Matricule   string `json:"matricule"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	se := sessionDe(r)
	if !s.resultatPatient(w, patients.ChangerPriseEnCharge(se.clinique.DB, id, req.OrganismeID, req.Matricule, se.utilisateur.Identifiant)) {
		return
	}
	details := "privé"
	if req.OrganismeID != nil {
		details = "conventionné, organisme n° " + itoa(*req.OrganismeID)
	}
	s.tracerPatient(r, audit.ModificationPatient, s.numero(r, id), "prise en charge : "+details)
	w.WriteHeader(http.StatusNoContent)
}

// ---------- Partie médicale ----------

func (s *Serveur) enregistrerMedical(w http.ResponseWriter, r *http.Request) {
	id, ok := idPatient(w, r)
	if !ok || !s.exiger(w, r, roles.ModifieMedical, "Seul un médecin peut modifier les antécédents et le groupe sanguin.") {
		return
	}
	var req patients.InfosMedicales
	if !lireJSON(w, r, &req) {
		return
	}
	se := sessionDe(r)
	if !s.resultatPatient(w, patients.EnregistrerInfosMedicales(se.clinique.DB, id, req, se.utilisateur.Identifiant)) {
		return
	}
	s.tracerPatient(r, audit.ModificationMedicale, s.numero(r, id), "antécédents et informations médicales")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Serveur) ajouterAllergie(w http.ResponseWriter, r *http.Request) {
	id, ok := idPatient(w, r)
	if !ok || !s.exiger(w, r, roles.SaisitConstantes, "Seuls les médecins et les infirmiers peuvent noter une allergie.") {
		return
	}
	var req patients.Allergie
	if !lireJSON(w, r, &req) {
		return
	}
	se := sessionDe(r)
	aid, err := patients.AjouterAllergie(se.clinique.DB, id, req, se.utilisateur.Identifiant)
	if !s.resultatPatient(w, err) {
		return
	}
	s.tracerPatient(r, audit.ModificationMedicale, s.numero(r, id), "allergie ajoutée")
	envoyerStatut(w, http.StatusCreated, map[string]int64{"id": aid})
}

func (s *Serveur) activerAllergie(w http.ResponseWriter, r *http.Request) {
	id, ok := idPatient(w, r)
	if !ok || !s.exiger(w, r, roles.SaisitConstantes, "Seuls les médecins et les infirmiers peuvent modifier les allergies.") {
		return
	}
	aid, ok := idChemin2(w, r, "aid")
	if !ok {
		return
	}
	var req struct {
		Actif bool `json:"actif"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	if !s.resultatPatient(w, patients.DefinirAllergieActive(sessionDe(r).clinique.DB, id, aid, req.Actif)) {
		return
	}
	etat := "allergie rétablie"
	if !req.Actif {
		etat = "allergie retirée"
	}
	s.tracerPatient(r, audit.ModificationMedicale, s.numero(r, id), etat)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Serveur) ajouterConstantes(w http.ResponseWriter, r *http.Request) {
	id, ok := idPatient(w, r)
	if !ok || !s.exiger(w, r, roles.SaisitConstantes, "Seuls les médecins et les infirmiers peuvent saisir les constantes vitales.") {
		return
	}
	var req patients.Constantes
	if !lireJSON(w, r, &req) {
		return
	}
	se := sessionDe(r)
	c, err := patients.AjouterConstantes(se.clinique.DB, id, req, se.utilisateur.Identifiant)
	if !s.resultatPatient(w, err) {
		return
	}
	s.tracerPatient(r, audit.AjoutConstantes, s.numero(r, id), "")
	envoyerStatut(w, http.StatusCreated, c)
}

// ---------- Documents ----------

// typesEnvoi sont les types annoncés acceptés pour l'envoi d'un document.
// Ce ne sont jamais ceux d'un formulaire : un autre site ne peut donc pas
// envoyer de fichier à la place de l'utilisateur.
var typesEnvoi = map[string]bool{
	"application/pdf": true, "image/png": true, "image/jpeg": true, "image/webp": true, "application/octet-stream": true,
}

func (s *Serveur) ajouterDocument(w http.ResponseWriter, r *http.Request) {
	id, ok := idPatient(w, r)
	if !ok || !s.exiger(w, r, roles.VoitMedical, "Les documents joints font partie du dossier médical : ils sont réservés aux soignants.") {
		return
	}
	if t, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); !typesEnvoi[t] {
		erreur(w, http.StatusUnsupportedMediaType, "Seuls les PDF et les images (PNG, JPEG, WebP) peuvent être joints.")
		return
	}
	contenu, err := io.ReadAll(http.MaxBytesReader(w, r.Body, patients.TailleMaxDocument+1))
	if err != nil {
		erreur(w, http.StatusRequestEntityTooLarge, "Le fichier est trop lourd : 5 Mo au maximum.")
		return
	}
	se := sessionDe(r)
	q := r.URL.Query()
	did, err := patients.AjouterDocument(se.clinique.DB, id, q.Get("nom"), q.Get("description"), contenu, se.utilisateur.Identifiant)
	if !s.resultatPatient(w, err) {
		return
	}
	s.tracerPatient(r, audit.AjoutDocument, s.numero(r, id), "document n° "+itoa(did))
	envoyerStatut(w, http.StatusCreated, map[string]int64{"id": did})
}

func (s *Serveur) lireDocument(w http.ResponseWriter, r *http.Request) {
	id, ok := idPatient(w, r)
	if !ok || !s.exiger(w, r, roles.VoitMedical, "Les documents joints font partie du dossier médical : ils sont réservés aux soignants.") {
		return
	}
	did, ok := idChemin2(w, r, "did")
	if !ok {
		return
	}
	d, contenu, err := patients.ContenuDocument(sessionDe(r).clinique.DB, id, did)
	if !s.resultatPatient(w, err) {
		return
	}
	s.tracerPatient(r, audit.ConsultationDocument, s.numero(r, id), "document n° "+itoa(did))
	h := w.Header()
	h.Set("Content-Type", d.Type)
	h.Set("Content-Disposition", "inline; filename*=UTF-8''"+url.PathEscape(d.NomFichier))
	h.Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; style-src 'unsafe-inline'; frame-ancestors 'self'")
	h.Set("X-Frame-Options", "SAMEORIGIN")
	h.Set("Cache-Control", "no-store")
	w.Write(contenu)
}

func (s *Serveur) activerDocument(w http.ResponseWriter, r *http.Request) {
	id, ok := idPatient(w, r)
	if !ok || !s.exiger(w, r, roles.VoitMedical, "Les documents joints font partie du dossier médical : ils sont réservés aux soignants.") {
		return
	}
	did, ok := idChemin2(w, r, "did")
	if !ok {
		return
	}
	var req struct {
		Actif bool `json:"actif"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	if !s.resultatPatient(w, patients.DefinirDocumentActif(sessionDe(r).clinique.DB, id, did, req.Actif)) {
		return
	}
	etat := "document rétabli"
	if !req.Actif {
		etat = "document retiré"
	}
	s.tracerPatient(r, audit.ModificationPatient, s.numero(r, id), etat+" (n° "+itoa(did)+")")
	w.WriteHeader(http.StatusNoContent)
}

// ---------- Outils ----------

// exiger vérifie un droit sur la partie médicale. Un refus est inscrit au
// journal d'audit.
func (s *Serveur) exiger(w http.ResponseWriter, r *http.Request, droit func(roles.Role) bool, message string) bool {
	se := sessionDe(r)
	if droit(se.utilisateur.Role) {
		return true
	}
	audit.Enregistrer(se.clinique.DB, audit.Entree{UtilisateurID: &se.utilisateur.ID, Identifiant: se.utilisateur.Identifiant,
		Action: audit.AccesRefuse, Cible: r.Method + " " + r.URL.Path, AdresseIP: ip(r)})
	erreur(w, http.StatusForbidden, message)
	return false
}

func (s *Serveur) resultatPatient(w http.ResponseWriter, err error) bool {
	if errors.Is(err, patients.ErrIntrouvable) {
		erreur(w, http.StatusNotFound, "Ce dossier n'existe pas.")
		return false
	}
	return s.resultat(w, err)
}

func (s *Serveur) tracerPatient(r *http.Request, action, numero, details string) {
	se := sessionDe(r)
	audit.Enregistrer(se.clinique.DB, audit.Entree{UtilisateurID: &se.utilisateur.ID, Identifiant: se.utilisateur.Identifiant,
		Action: action, Cible: numero, Details: details, AdresseIP: ip(r)})
}

// numero renvoie le numéro de dossier d'un patient, pour le journal.
func (s *Serveur) numero(r *http.Request, id int64) string {
	if p, err := patients.Lire(sessionDe(r).clinique.DB, id); err == nil {
		return p.Numero
	}
	return "patient:" + itoa(id)
}

func idPatient(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, ok := idChemin(w, r)
	if ok && id == 0 {
		erreur(w, http.StatusNotFound, "Adresse inconnue.")
		return 0, false
	}
	return id, ok
}

func idChemin2(w http.ResponseWriter, r *http.Request, nom string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(nom), 10, 64)
	if err != nil || id <= 0 {
		erreur(w, http.StatusNotFound, "Adresse inconnue.")
		return 0, false
	}
	return id, true
}

// envoyerStatut envoie une réponse JSON avec un statut autre que 200.
func envoyerStatut(w http.ResponseWriter, statut int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(statut)
	json.NewEncoder(w).Encode(v)
}

// chercherDansLeGroupe cherche les patients des autres sites du groupe
// (multi-sites) que ce site n'a pas encore ouverts chez lui.
func (s *Serveur) chercherDansLeGroupe(w http.ResponseWriter, r *http.Request) {
	l, err := synchro.ChercherDansLeGroupe(sessionDe(r).clinique.DB, r.URL.Query().Get("q"))
	if err != nil {
		erreurInterne(w, err)
		return
	}
	envoyer(w, l)
}

// reprendreDossier ouvre ici le dossier d'un patient venu d'un autre site
// du groupe. Il garde son numéro ; les modifications faites dans un site
// ou dans l'autre se rejoignent ensuite.
func (s *Serveur) reprendreDossier(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Site  string `json:"site"`
		Ligne int64  `json:"ligne"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	se := sessionDe(r)
	id, err := synchro.Reprendre(se.clinique.DB, req.Site, req.Ligne, se.utilisateur.Identifiant)
	if errors.Is(err, synchro.ErrDossierInconnu) {
		erreur(w, http.StatusNotFound, "Ce dossier n'est pas (ou plus) dans le groupe.")
		return
	}
	if err != nil {
		erreurInterne(w, err)
		return
	}
	p, err := patients.Lire(se.clinique.DB, id)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	s.tracerPatient(r, audit.RepriseDossier, p.Numero, "dossier venu du site "+req.Site)
	envoyer(w, map[string]any{"id": id, "numero": p.Numero})
}
