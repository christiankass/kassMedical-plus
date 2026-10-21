package serveur

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/christiankass/kassmedical-plus/internal/audit"
	"github.com/christiankass/kassmedical-plus/internal/consultations"
	"github.com/christiankass/kassmedical-plus/internal/parametres"
	"github.com/christiankass/kassmedical-plus/internal/pharmacie"
	"github.com/christiankass/kassmedical-plus/internal/roles"
)

// Les adresses /api/pharmacie/... servent le module « pharmacie »,
// réservé au pharmacien. Le médecin rédige l'ordonnance depuis la
// consultation (/api/consultations/{id}/ordonnance).

func (s *Serveur) resultatPharmacie(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, pharmacie.ErrIntrouvable):
		erreur(w, http.StatusNotFound, "Cet élément n'existe pas.")
		return false
	case errors.Is(err, pharmacie.ErrPasAuteur):
		erreur(w, http.StatusForbidden, "Seul le médecin qui a ouvert cette consultation peut modifier son ordonnance.")
		return false
	}
	return s.resultat(w, err)
}

func (s *Serveur) tracerPharmacie(r *http.Request, action, cible, details string) {
	se := sessionDe(r)
	audit.Enregistrer(se.clinique.DB, audit.Entree{UtilisateurID: &se.utilisateur.ID, Identifiant: se.utilisateur.Identifiant,
		Action: action, Cible: cible, Details: details, AdresseIP: ip(r)})
}

// ---------- Côté médecin ----------

// produitsPrescription renvoie les produits du catalogue que le médecin
// peut prescrire, avec leur stock (sans le prix d'achat).
func (s *Serveur) produitsPrescription(w http.ResponseWriter, r *http.Request) {
	l, err := pharmacie.Produits(sessionDe(r).clinique.DB, r.URL.Query().Get("q"), false)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	if len(l) > 20 {
		l = l[:20]
	}
	envoyer(w, l)
}

func (s *Serveur) definirOrdonnance(w http.ResponseWriter, r *http.Request) {
	id, ok := idChemin(w, r)
	if !ok {
		return
	}
	var req []pharmacie.LigneOrdonnance
	if !lireJSON(w, r, &req) {
		return
	}
	se := sessionDe(r)
	o, err := pharmacie.DefinirOrdonnance(se.clinique.DB, id, se.utilisateur.ID, req)
	if !s.resultatPharmacie(w, err) {
		return
	}
	noms := []string{}
	for _, l := range req {
		noms = append(noms, strings.TrimSpace(l.Libelle))
	}
	if o != nil {
		noms = noms[:0]
		for _, l := range o.Lignes {
			noms = append(noms, l.Libelle)
		}
	}
	details := "consultation n° " + itoa(id) + ", ordonnance effacée"
	if len(noms) > 0 {
		details = "consultation n° " + itoa(id) + " : " + strings.Join(noms, ", ")
	}
	s.tracerPatient(r, audit.RedactionOrdonnance, s.numeroConsultation(r, id), details)
	envoyer(w, o)
}

// lireOrdonnance sert l'ordonnance imprimable, au médecin comme au
// pharmacien. Un pharmacien ne voit que les ordonnances émises.
func (s *Serveur) lireOrdonnance(w http.ResponseWriter, r *http.Request) {
	id, ok := idChemin(w, r)
	if !ok {
		return
	}
	se := sessionDe(r)
	role := se.utilisateur.Role
	if role != roles.Medecin && role != roles.Pharmacien {
		m, _ := roles.Trouver("pharmacie")
		s.verifierAcces(w, r, m)
		return
	}
	o, err := pharmacie.LireOrdonnance(se.clinique.DB, id)
	if !s.resultatPharmacie(w, err) {
		return
	}
	if role == roles.Pharmacien && o.Statut == "redaction" {
		erreur(w, http.StatusNotFound, "Cette ordonnance n'est pas encore envoyée à la pharmacie.")
		return
	}
	// L'en-tête de la clinique, pour l'impression.
	c, err := parametres.LireCoordonnees(se.clinique.DB)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	envoyer(w, map[string]any{"ordonnance": o, "clinique": c})
}

// ---------- Côté pharmacien ----------

// tableauPharmacie renvoie les ordonnances à délivrer et celles traitées
// aujourd'hui, les ventes du jour et les alertes.
func (s *Serveur) tableauPharmacie(w http.ResponseWriter, r *http.Request) {
	db := sessionDe(r).clinique.DB
	debut := consultations.DebutDuJour()
	ordonnances, err := pharmacie.ADelivrer(db, debut)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	ventes, err := pharmacie.VentesDepuis(db, debut)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	alertes, err := pharmacie.Alertes(db)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	c, err := parametres.LireCoordonnees(db)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	envoyer(w, map[string]any{"ordonnances": ordonnances, "ventes": ventes, "alertes": alertes,
		"joursAlerte": pharmacie.JoursAlertePeremption, "monnaie": c.Monnaie})
}

func (s *Serveur) produitsPharmacie(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	l, err := pharmacie.Produits(sessionDe(r).clinique.DB, q.Get("q"), q.Get("inactifs") == "1")
	if err != nil {
		erreurInterne(w, err)
		return
	}
	envoyer(w, l)
}

func (s *Serveur) ficheProduit(w http.ResponseWriter, r *http.Request) {
	id, ok := idChemin(w, r)
	if !ok {
		return
	}
	db := sessionDe(r).clinique.DB
	p, err := pharmacie.LireProduit(db, id)
	if !s.resultatPharmacie(w, err) {
		return
	}
	lots, err := pharmacie.Lots(db, id)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	mouvements, err := pharmacie.Mouvements(db, id)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	envoyer(w, map[string]any{"produit": p, "lots": lots, "mouvements": mouvements})
}

func (s *Serveur) enregistrerProduit(w http.ResponseWriter, r *http.Request) {
	id, ok := idChemin(w, r)
	if !ok {
		return
	}
	var p pharmacie.Produit
	if !lireJSON(w, r, &p) {
		return
	}
	p.ID = id
	if id == 0 {
		p.Actif = true
	}
	db := sessionDe(r).clinique.DB
	nouveau, err := pharmacie.EnregistrerProduit(db, p)
	if !s.resultatPharmacie(w, err) {
		return
	}
	quoi := "modifié"
	if id == 0 {
		quoi = "ajouté"
	} else if !p.Actif {
		quoi = "retiré du catalogue"
	}
	s.tracerPharmacie(r, audit.ModificationProduit, strings.ToUpper(strings.TrimSpace(p.Code)),
		fmt.Sprintf("%s %s, prix %d, stock de sécurité %d", strings.TrimSpace(p.Nom), quoi, p.PrixVente, p.StockSecurite))
	res, err := pharmacie.LireProduit(db, nouveau)
	if !s.resultatPharmacie(w, err) {
		return
	}
	statut := http.StatusOK
	if id == 0 {
		statut = http.StatusCreated
	}
	envoyerStatut(w, statut, res)
}

func (s *Serveur) catalogueDeDepart(w http.ResponseWriter, r *http.Request) {
	n, err := pharmacie.AjouterCatalogueDeDepart(sessionDe(r).clinique.DB)
	if !s.resultatPharmacie(w, err) {
		return
	}
	s.tracerPharmacie(r, audit.ModificationProduit, "catalogue", fmt.Sprintf("liste de départ : %d produits ajoutés", n))
	envoyer(w, map[string]int{"ajoutes": n})
}

func (s *Serveur) livraisons(w http.ResponseWriter, r *http.Request) {
	l, err := pharmacie.Livraisons(sessionDe(r).clinique.DB)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	envoyer(w, l)
}

func (s *Serveur) enregistrerLivraison(w http.ResponseWriter, r *http.Request) {
	var req pharmacie.NouvelleLivraison
	if !lireJSON(w, r, &req) {
		return
	}
	se := sessionDe(r)
	id, err := pharmacie.EnregistrerLivraison(se.clinique.DB, req, se.utilisateur.Identifiant)
	if !s.resultatPharmacie(w, err) {
		return
	}
	s.tracerPharmacie(r, audit.LivraisonPharmacie, "livraison n° "+itoa(id),
		fmt.Sprintf("%s, %d lignes", strings.TrimSpace(req.Fournisseur), len(req.Lignes)))
	envoyerStatut(w, http.StatusCreated, map[string]int64{"id": id})
}

func (s *Serveur) ajusterLot(w http.ResponseWriter, r *http.Request) {
	id, ok := idChemin(w, r)
	if !ok {
		return
	}
	var req struct {
		Quantite int64  `json:"quantite"`
		Motif    string `json:"motif"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	se := sessionDe(r)
	l, err := pharmacie.AjusterLot(se.clinique.DB, id, req.Quantite, req.Motif, se.utilisateur.Identifiant)
	if !s.resultatPharmacie(w, err) {
		return
	}
	s.tracerPharmacie(r, audit.AjustementStock, "lot n° "+itoa(id),
		fmt.Sprintf("quantité corrigée à %d : %s", req.Quantite, strings.TrimSpace(req.Motif)))
	envoyer(w, l)
}

func (s *Serveur) delivrerOrdonnance(w http.ResponseWriter, r *http.Request) {
	id, ok := idChemin(w, r)
	if !ok {
		return
	}
	var req []pharmacie.Delivrance
	if !lireJSON(w, r, &req) {
		return
	}
	se := sessionDe(r)
	o, err := pharmacie.Delivrer(se.clinique.DB, id, req, se.utilisateur.Identifiant)
	if !s.resultatPharmacie(w, err) {
		return
	}
	s.tracerPatient(r, audit.DelivranceOrdonnance, o.Patient.Numero,
		fmt.Sprintf("ordonnance n° %d : %s, montant %d", id, libelleStatut[o.Statut], o.Total))
	envoyer(w, o)
}

var libelleStatut = map[string]string{
	"delivree": "délivrée", "partielle": "délivrée en partie", "non_delivree": "rien délivré",
}

func (s *Serveur) vendre(w http.ResponseWriter, r *http.Request) {
	var req pharmacie.NouvelleVente
	if !lireJSON(w, r, &req) {
		return
	}
	se := sessionDe(r)
	v, err := pharmacie.Vendre(se.clinique.DB, req, se.utilisateur.Identifiant)
	if !s.resultatPharmacie(w, err) {
		return
	}
	client := v.Client
	if client == "" {
		client = "client de passage"
	}
	s.tracerPharmacie(r, audit.VenteComptoir, "vente n° "+itoa(v.ID), fmt.Sprintf("%s, %d produits, montant %d", client, len(v.Lignes), v.Total))
	envoyerStatut(w, http.StatusCreated, v)
}
