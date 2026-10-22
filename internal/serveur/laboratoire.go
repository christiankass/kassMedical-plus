package serveur

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"

	"github.com/christiankass/kassmedical-plus/internal/audit"
	"github.com/christiankass/kassmedical-plus/internal/laboratoire"
	"github.com/christiankass/kassmedical-plus/internal/parametres"
	"github.com/christiankass/kassmedical-plus/internal/patients"
	"github.com/christiankass/kassmedical-plus/internal/roles"
)

// Les adresses /api/laboratoire/... servent le module « laboratoire » :
// le technicien de laboratoire et le médecin (qui fait aussi
// l'échographie). Le médecin demande les examens depuis la consultation.

func (s *Serveur) resultatLabo(w http.ResponseWriter, err error) bool {
	if errors.Is(err, laboratoire.ErrIntrouvable) || errors.Is(err, patients.ErrIntrouvable) {
		erreur(w, http.StatusNotFound, "Cet élément n'existe pas.")
		return false
	}
	return s.resultat(w, err)
}

// typeChemin lit « labo » ou « imagerie » dans l'adresse.
func typeChemin(w http.ResponseWriter, r *http.Request) (string, bool) {
	t := r.PathValue("type")
	if t == "" {
		t = r.URL.Query().Get("type")
	}
	if t != "labo" && t != "imagerie" {
		erreur(w, http.StatusNotFound, "Adresse inconnue.")
		return "", false
	}
	return t, true
}

func (s *Serveur) tableauLaboratoire(w http.ResponseWriter, r *http.Request) {
	t, ok := typeChemin(w, r)
	if !ok {
		return
	}
	db := sessionDe(r).clinique.DB
	tab, err := laboratoire.LireTableau(db, t)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	c, err := parametres.LireCoordonnees(db)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	envoyer(w, map[string]any{"bons": tab.Bons, "compteurs": tab.Compteurs, "monnaie": c.Monnaie})
}

// bonChemin lit la consultation et le type d'un bon dans l'adresse.
func bonChemin(w http.ResponseWriter, r *http.Request) (int64, string, bool) {
	id, ok := idChemin2(w, r, "id")
	if !ok {
		return 0, "", false
	}
	t, ok := typeChemin(w, r)
	return id, t, ok
}

// lireBon sert un bon, avec l'en-tête de la clinique pour l'impression
// des étiquettes et de la fiche de résultats.
func (s *Serveur) lireBon(w http.ResponseWriter, r *http.Request) {
	id, t, ok := bonChemin(w, r)
	if !ok {
		return
	}
	db := sessionDe(r).clinique.DB
	b, err := laboratoire.LireBon(db, id, t)
	if !s.resultatLabo(w, err) {
		return
	}
	c, err := parametres.LireCoordonnees(db)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	if b.Etat == "valide" || b.Etat == "a_valider" {
		s.tracerPatient(r, audit.ConsultationResultats, b.Patient.Numero, "bon "+b.Numero)
	}
	envoyer(w, map[string]any{"bon": b, "clinique": c})
}

func (s *Serveur) prendreBon(w http.ResponseWriter, r *http.Request) {
	id, t, ok := bonChemin(w, r)
	if !ok {
		return
	}
	se := sessionDe(r)
	b, err := laboratoire.Prendre(se.clinique.DB, id, t, se.utilisateur.Identifiant)
	if !s.resultatLabo(w, err) {
		return
	}
	s.tracerPatient(r, audit.PriseEnChargeExamen, b.Patient.Numero, "bon "+b.Numero+" : "+libellesBon(b))
	envoyer(w, b)
}

func (s *Serveur) enregistrerResultats(w http.ResponseWriter, r *http.Request) {
	id, t, ok := bonChemin(w, r)
	if !ok {
		return
	}
	var req struct {
		Saisies []laboratoire.Saisie `json:"saisies"`
		Valider bool                 `json:"valider"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	se := sessionDe(r)
	b, err := laboratoire.Enregistrer(se.clinique.DB, id, t, req.Saisies, req.Valider, se.utilisateur.Identifiant)
	if !s.resultatLabo(w, err) {
		return
	}
	action := audit.SaisieResultats
	if req.Valider {
		action = audit.ValidationResultats
	}
	s.tracerPatient(r, action, b.Patient.Numero, "bon "+b.Numero+" : "+libellesBon(b))
	envoyer(w, b)
}

func libellesBon(b *laboratoire.Bon) string {
	l := []string{}
	for _, x := range b.Lignes {
		l = append(l, x.Libelle)
	}
	return strings.Join(l, ", ")
}

// ---------- Images d'imagerie ----------

func (s *Serveur) ajouterImage(w http.ResponseWriter, r *http.Request) {
	id, ok := idChemin2(w, r, "id")
	if !ok {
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
	did, err := laboratoire.AjouterImage(se.clinique.DB, id, r.URL.Query().Get("nom"), contenu, se.utilisateur.Identifiant)
	if !s.resultatLabo(w, err) {
		return
	}
	s.tracerLabo(r, audit.AjoutDocument, "analyse n° "+itoa(id), "image n° "+itoa(did))
	envoyerStatut(w, http.StatusCreated, map[string]int64{"id": did})
}

func (s *Serveur) lireImage(w http.ResponseWriter, r *http.Request) {
	id, ok := idChemin2(w, r, "id")
	if !ok {
		return
	}
	did, ok := idChemin2(w, r, "did")
	if !ok {
		return
	}
	d, contenu, err := laboratoire.ContenuImage(sessionDe(r).clinique.DB, id, did)
	if !s.resultatLabo(w, err) {
		return
	}
	s.tracerLabo(r, audit.ConsultationDocument, "analyse n° "+itoa(id), "image n° "+itoa(did))
	h := w.Header()
	h.Set("Content-Type", d.Type)
	h.Set("Content-Disposition", "inline; filename*=UTF-8''"+url.PathEscape(d.NomFichier))
	h.Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; style-src 'unsafe-inline'; frame-ancestors 'self'")
	h.Set("X-Frame-Options", "SAMEORIGIN")
	h.Set("Cache-Control", "no-store")
	w.Write(contenu)
}

func (s *Serveur) retirerImage(w http.ResponseWriter, r *http.Request) {
	id, ok := idChemin2(w, r, "id")
	if !ok {
		return
	}
	did, ok := idChemin2(w, r, "did")
	if !ok {
		return
	}
	if !s.resultatLabo(w, laboratoire.RetirerImage(sessionDe(r).clinique.DB, id, did)) {
		return
	}
	s.tracerLabo(r, audit.ModificationMedicale, "analyse n° "+itoa(id), "image n° "+itoa(did)+" retirée")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Serveur) tracerLabo(r *http.Request, action, cible, details string) {
	se := sessionDe(r)
	audit.Enregistrer(se.clinique.DB, audit.Entree{UtilisateurID: &se.utilisateur.ID, Identifiant: se.utilisateur.Identifiant,
		Action: action, Cible: cible, Details: details, AdresseIP: ip(r)})
}

// ---------- Catalogue ----------

func (s *Serveur) catalogueLaboratoire(w http.ResponseWriter, r *http.Request) {
	db := sessionDe(r).clinique.DB
	l, err := laboratoire.Catalogue(db, "", true)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	c, err := parametres.LireCoordonnees(db)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	envoyer(w, map[string]any{"examens": l, "monnaie": c.Monnaie})
}

func (s *Serveur) enregistrerExamen(w http.ResponseWriter, r *http.Request) {
	id, ok := idChemin(w, r)
	if !ok {
		return
	}
	var e laboratoire.Examen
	if !lireJSON(w, r, &e) {
		return
	}
	e.ID = id
	res, err := laboratoire.EnregistrerExamen(sessionDe(r).clinique.DB, e)
	if !s.resultatLabo(w, err) {
		return
	}
	s.tracerLabo(r, audit.ModificationExamen, res.Code, res.Libelle)
	envoyer(w, res)
}

// ---------- Dossier du patient ----------

// resultatsPatient renvoie les examens rendus d'un patient, pour son
// dossier. Ils font partie du dossier médical.
func (s *Serveur) resultatsPatient(w http.ResponseWriter, r *http.Request) {
	id, ok := idPatient(w, r)
	if !ok || !s.exiger(w, r, roles.VoitMedical, "Les résultats d'examens font partie du dossier médical : ils sont réservés aux soignants.") {
		return
	}
	l, err := laboratoire.ResultatsPatient(sessionDe(r).clinique.DB, id)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	envoyer(w, l)
}
