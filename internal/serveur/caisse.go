package serveur

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/christiankass/kassmedical-plus/internal/audit"
	"github.com/christiankass/kassmedical-plus/internal/caisse"
	"github.com/christiankass/kassmedical-plus/internal/paiement"
	"github.com/christiankass/kassmedical-plus/internal/parametres"
	"github.com/christiankass/kassmedical-plus/internal/patients"
	"github.com/christiankass/kassmedical-plus/internal/roles"
)

// Les adresses /api/caisse/... servent le module « caisse » : le
// caissier et le directeur. Le caissier voit l'identité du patient, qui
// paie et ce qui est facturé, jamais le dossier médical.

func (s *Serveur) resultatCaisse(w http.ResponseWriter, err error) bool {
	if errors.Is(err, caisse.ErrIntrouvable) {
		erreur(w, http.StatusNotFound, "Cet élément n'existe pas.")
		return false
	}
	return s.resultat(w, err)
}

func auteurCaisse(r *http.Request) caisse.Auteur {
	u := sessionDe(r).utilisateur
	return caisse.Auteur{ID: u.ID, Nom: u.NomComplet, Directeur: u.Role == roles.Directeur}
}

func (s *Serveur) tracerCaisse(r *http.Request, action, cible, details string) {
	se := sessionDe(r)
	audit.Enregistrer(se.clinique.DB, audit.Entree{UtilisateurID: &se.utilisateur.ID, Identifiant: se.utilisateur.Identifiant,
		Action: action, Cible: cible, Details: details, AdresseIP: ip(r)})
}

func (s *Serveur) tableauCaisse(w http.ResponseWriter, r *http.Request) {
	se := sessionDe(r)
	db := se.clinique.DB
	t, err := caisse.LireTableau(db, se.utilisateur.ID)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	c, err := parametres.LireCoordonnees(db)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	envoyer(w, map[string]any{
		"attente": t.Attente, "compteurs": t.Compteurs, "taux": t.Taux,
		"monnaie": c.Monnaie, "monnaieSecondaire": c.MonnaieSecondaire, "remiseMax": c.RemiseMax,
		"directeur": se.utilisateur.Role == roles.Directeur,
	})
}

func (s *Serveur) definirTaux(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Taux float64 `json:"taux"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	t, err := caisse.DefinirTaux(sessionDe(r).clinique.DB, req.Taux, auteurCaisse(r).Nom)
	if !s.resultatCaisse(w, err) {
		return
	}
	s.tracerCaisse(r, audit.TauxChange, t.Jour, fmt.Sprintf("1 %s = %g", t.Monnaie, t.Taux))
	envoyer(w, t)
}

// chercherPatientsCaisse cherche un patient par nom, numéro ou téléphone
// (identité seulement).
func (s *Serveur) chercherPatientsCaisse(w http.ResponseWriter, r *http.Request) {
	l, err := patients.Chercher(sessionDe(r).clinique.DB, r.URL.Query().Get("q"), false)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	if len(l) > 20 {
		l = l[:20]
	}
	envoyer(w, l)
}

// patientCaisse renvoie ce qu'un patient doit encore : les éléments à
// facturer et ses factures non soldées.
func (s *Serveur) patientCaisse(w http.ResponseWriter, r *http.Request) {
	id, ok := idChemin(w, r)
	if !ok {
		return
	}
	db := sessionDe(r).clinique.DB
	p, err := caisse.LirePatient(db, id)
	if !s.resultatCaisse(w, err) {
		return
	}
	elements, err := caisse.AFacturer(db, id)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	factures, err := caisse.Factures(db, caisse.Filtre{PatientID: &id})
	if err != nil {
		erreurInterne(w, err)
		return
	}
	envoyer(w, map[string]any{"patient": p, "elements": elements, "factures": factures})
}

func (s *Serveur) venteCaisse(w http.ResponseWriter, r *http.Request) {
	id, ok := idChemin(w, r)
	if !ok {
		return
	}
	e, err := caisse.Vente(sessionDe(r).clinique.DB, id)
	if !s.resultatCaisse(w, err) {
		return
	}
	envoyer(w, map[string]any{"client": e.Client, "elements": []caisse.Element{*e}})
}

func (s *Serveur) tarifsCaisse(w http.ResponseWriter, r *http.Request) {
	l, err := caisse.Tarifs(sessionDe(r).clinique.DB, r.URL.Query().Get("q"))
	if err != nil {
		erreurInterne(w, err)
		return
	}
	envoyer(w, l)
}

func nomFacture(f *caisse.Facture) string {
	if f.Patient != nil {
		return f.Patient.NomComplet + " (" + f.Patient.Numero + ")"
	}
	if f.Client != "" {
		return f.Client
	}
	return "client de passage"
}

func (s *Serveur) creerFacture(w http.ResponseWriter, r *http.Request) {
	var req caisse.NouvelleFacture
	if !lireJSON(w, r, &req) {
		return
	}
	f, err := caisse.Creer(sessionDe(r).clinique.DB, req, auteurCaisse(r))
	if !s.resultatCaisse(w, err) {
		return
	}
	details := fmt.Sprintf("%s, %d lignes, total %d", nomFacture(f), len(f.Lignes), f.Total)
	if f.Remise > 0 {
		details += fmt.Sprintf(", remise %d (%s)", f.Remise, f.MotifRemise)
	}
	if f.PartOrganisme > 0 {
		details += fmt.Sprintf(", part %s %d", f.Organisme, f.PartOrganisme)
	}
	if f.ProForma {
		details = "pro forma : " + details
	}
	s.tracerCaisse(r, audit.CreationFacture, f.Numero, details)
	envoyerStatut(w, http.StatusCreated, f)
}

func (s *Serveur) listeFactures(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	l, err := caisse.Factures(sessionDe(r).clinique.DB, caisse.Filtre{Q: q.Get("q"), Jour: q.Get("jour"), Etat: q.Get("etat")})
	if !s.resultatCaisse(w, err) {
		return
	}
	envoyer(w, l)
}

// lireFacture renvoie une facture et l'en-tête de la clinique (pour
// l'imprimer).
func (s *Serveur) lireFacture(w http.ResponseWriter, r *http.Request) {
	id, ok := idChemin(w, r)
	if !ok {
		return
	}
	db := sessionDe(r).clinique.DB
	f, err := caisse.Lire(db, id)
	if !s.resultatCaisse(w, err) {
		return
	}
	c, err := parametres.LireCoordonnees(db)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	mobiles, err := caisse.MobilesDeLaFacture(db, id)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	// Le Mobile Money n'est proposé que si la clinique a son compte de
	// paiement, et jamais depuis le serveur en ligne.
	compte, err := paiement.LireCompte(db)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	envoyer(w, map[string]any{"facture": f, "clinique": c, "mobiles": mobiles, "mobile": compte.Configure && !s.EnLigne})
}

func (s *Serveur) encaisser(w http.ResponseWriter, r *http.Request) {
	id, ok := idChemin(w, r)
	if !ok {
		return
	}
	var req caisse.NouveauPaiement
	if !lireJSON(w, r, &req) {
		return
	}
	f, p, err := caisse.Encaisser(sessionDe(r).clinique.DB, id, req, auteurCaisse(r))
	if !s.resultatCaisse(w, err) {
		return
	}
	if p != nil {
		details := fmt.Sprintf("facture %s, %d (%s", f.Numero, p.Montant, p.Mode)
		if p.Taux != 1 {
			details += fmt.Sprintf(", %g %s au taux %g", p.Recu, p.Monnaie, p.Taux)
		}
		details += ")"
		if f.Reste > 0 {
			details += fmt.Sprintf(", reste %d", f.Reste)
		}
		s.tracerCaisse(r, audit.Encaissement, p.Numero, details)
	}
	envoyerStatut(w, http.StatusCreated, map[string]any{"facture": f, "paiement": p})
}

func (s *Serveur) annulerFacture(w http.ResponseWriter, r *http.Request) {
	id, ok := idChemin(w, r)
	if !ok {
		return
	}
	var req struct {
		Motif string `json:"motif"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	f, err := caisse.Annuler(sessionDe(r).clinique.DB, id, req.Motif, auteurCaisse(r))
	if !s.resultatCaisse(w, err) {
		return
	}
	details := nomFacture(f) + ", motif : " + f.MotifAnnulation
	if f.Paye > 0 {
		details += fmt.Sprintf(", %d remboursé", f.Paye)
	}
	s.tracerCaisse(r, audit.AnnulationFacture, f.Numero, details)
	envoyer(w, f)
}

// clotureCaisse renvoie la caisse ouverte de l'utilisateur et les
// dernières clôtures (les siennes ; toutes pour le directeur).
func (s *Serveur) clotureCaisse(w http.ResponseWriter, r *http.Request) {
	se := sessionDe(r)
	db := se.clinique.DB
	c, err := caisse.LireCaisse(db, se.utilisateur.ID)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	var de *int64
	if se.utilisateur.Role != roles.Directeur {
		de = &se.utilisateur.ID
	}
	l, err := caisse.Clotures(db, de, 0)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	envoyer(w, map[string]any{"caisse": c, "clotures": l})
}

func (s *Serveur) cloturer(w http.ResponseWriter, r *http.Request) {
	var req struct {
		EspecesComptees int64   `json:"especesComptees"`
		DeviseComptee   float64 `json:"deviseComptee"`
		Note            string  `json:"note"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	c, err := caisse.Cloturer(sessionDe(r).clinique.DB, auteurCaisse(r), req.EspecesComptees, req.DeviseComptee, req.Note)
	if !s.resultatCaisse(w, err) {
		return
	}
	t := c.Totaux
	details := fmt.Sprintf("%d encaissements, espèces attendues %d, comptées %d, carte %d, Mobile Money %d", t.Nombre, t.Especes,
		c.EspecesComptees, t.Carte, t.Mobile)
	if t.Devise != 0 || c.DeviseComptee != 0 {
		details += fmt.Sprintf(", devise attendue %.2f, comptée %.2f", float64(t.Devise)/100, float64(c.DeviseComptee)/100)
	}
	s.tracerCaisse(r, audit.ClotureCaisse, "clôture n° "+itoa(c.ID), details)
	envoyerStatut(w, http.StatusCreated, c)
}

func (s *Serveur) organismesReleve(w http.ResponseWriter, r *http.Request) {
	l, err := caisse.Organismes(sessionDe(r).clinique.DB, r.URL.Query().Get("mois"))
	if !s.resultatCaisse(w, err) {
		return
	}
	envoyer(w, l)
}

func (s *Serveur) releve(w http.ResponseWriter, r *http.Request) {
	id, ok := idChemin(w, r)
	if !ok {
		return
	}
	db := sessionDe(r).clinique.DB
	rel, err := caisse.LireReleve(db, id, strings.TrimSpace(r.URL.Query().Get("mois")))
	if !s.resultatCaisse(w, err) {
		return
	}
	c, err := parametres.LireCoordonnees(db)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	envoyer(w, map[string]any{"releve": rel, "clinique": c})
}
