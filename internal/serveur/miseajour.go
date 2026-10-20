package serveur

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/audit"
	"github.com/christiankass/kassmedical-plus/internal/miseajour"
)

// Le directeur d'une clinique et l'administrateur kassMedical+ voient
// quand une nouvelle version existe et peuvent l'installer d'un clic.
// L'installation redémarre le serveur : tous les postes sont coupés
// quelques secondes, puis la page se recharge toute seule.

func (s *Serveur) etatMiseAJour(w http.ResponseWriter, r *http.Request) {
	if s.MiseAJour == nil {
		envoyer(w, miseajour.Etat{})
		return
	}
	// Une vérification plus vieille qu'un quart d'heure est refaite, pour
	// que le bandeau apparaisse sans attendre la vérification des 6 heures.
	e := s.MiseAJour.Etat()
	vieux := true
	if t, err := time.Parse(time.RFC3339, e.VerifieLe); err == nil {
		vieux = time.Since(t) > 15*time.Minute
	}
	if s.MiseAJour.Active() && !e.EnCours && (vieux || r.URL.Query().Get("verifier") == "1") {
		ctx, annuler := context.WithTimeout(r.Context(), 15*time.Second)
		s.MiseAJour.Verifier(ctx)
		annuler()
	}
	envoyer(w, s.MiseAJour.Etat())
}

// installerMiseAJour lance l'installation et répond tout de suite ; la
// page suit l'avancement avec etatMiseAJour.
func (s *Serveur) installerMiseAJour(w http.ResponseWriter, r *http.Request) {
	if s.MiseAJour == nil || s.Redemarrer == nil {
		erreur(w, http.StatusBadRequest, "Cette version de kassMedical+ ne se met pas à jour toute seule.")
		return
	}
	etat := s.MiseAJour.Etat()
	if etat.Disponible == nil {
		erreur(w, http.StatusBadRequest, "Aucune mise à jour à installer.")
		return
	}
	if etat.EnCours {
		erreur(w, http.StatusConflict, "L'installation est déjà en cours.")
		return
	}
	details := "version n° " + strconv.Itoa(etat.Actuelle) + " vers n° " + strconv.Itoa(etat.Disponible.Numero)
	if u := adminDe(r); u != nil {
		audit.Enregistrer(s.Plateforme.DB, audit.Entree{UtilisateurID: &u.ID, Identifiant: u.Identifiant,
			Action: audit.MiseAJour, Details: details, AdresseIP: ip(r)})
	} else {
		se := sessionDe(r)
		audit.Enregistrer(se.clinique.DB, audit.Entree{UtilisateurID: &se.utilisateur.ID, Identifiant: se.utilisateur.Identifiant,
			Action: audit.MiseAJour, Details: details, AdresseIP: ip(r)})
	}
	go func() {
		ctx, annuler := context.WithTimeout(context.Background(), 15*time.Minute)
		defer annuler()
		if f, err := s.MiseAJour.Installer(ctx, s.Exe); err == nil {
			s.Redemarrer(f.Numero)
		}
	}()
	envoyerStatut(w, http.StatusAccepted, s.MiseAJour.Etat())
}
