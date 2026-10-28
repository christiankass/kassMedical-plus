package serveur

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func TestDesactiverPuisSupprimerUneClinique(t *testing.T) {
	srv, reg, code := plateformeDeTest(t)
	admin := installer(t, srv, code)
	creerCliniqueTest(t, srv, admin)
	dir := nouveauClient()
	if rep := connecter(t, dir, srv.URL, "sg2026", "directeur", "direction2026"); rep.StatusCode != http.StatusOK {
		t.Fatalf("connexion : %d", rep.StatusCode)
	}
	url := srv.URL + "/api/admin/cliniques/sg2026"

	// On ne supprime pas une clinique encore active.
	if st := envoyerJSON(t, admin, "DELETE", url, map[string]string{"confirmation": "sg2026"}, nil); st != http.StatusBadRequest {
		t.Fatalf("suppression d'une clinique active : %d", st)
	}

	// Désactivée : le directeur déjà connecté est arrêté, et personne ne
	// peut plus se connecter.
	if st := envoyerJSON(t, admin, "PUT", url+"/activation", map[string]bool{"desactivee": true}, nil); st != http.StatusNoContent {
		t.Fatalf("désactivation : %d", st)
	}
	if s := statut(t, dir, srv.URL+"/api/moi"); s != http.StatusForbidden {
		t.Fatalf("session après désactivation : %d", s)
	}
	if rep := connecter(t, nouveauClient(), srv.URL, "sg2026", "directeur", "direction2026"); rep.StatusCode != http.StatusForbidden {
		t.Fatalf("connexion après désactivation : %d", rep.StatusCode)
	}
	var liste []FicheClinique
	envoyerJSON(t, admin, "GET", srv.URL+"/api/admin/cliniques", nil, &liste)
	if len(liste) != 1 || !liste[0].Desactivee {
		t.Fatalf("liste : %+v", liste)
	}

	// Réactivée : tout remarche.
	if st := envoyerJSON(t, admin, "PUT", url+"/activation", map[string]bool{"desactivee": false}, nil); st != http.StatusNoContent {
		t.Fatalf("réactivation : %d", st)
	}
	if s := statut(t, dir, srv.URL+"/api/moi"); s != http.StatusOK {
		t.Fatalf("session après réactivation : %d", s)
	}

	// Suppression : il faut retaper le code ; le fichier part à la corbeille.
	envoyerJSON(t, admin, "PUT", url+"/activation", map[string]bool{"desactivee": true}, nil)
	if st := envoyerJSON(t, admin, "DELETE", url, map[string]string{"confirmation": "autre"}, nil); st != http.StatusBadRequest {
		t.Fatalf("suppression sans le bon code : %d", st)
	}
	if st := envoyerJSON(t, admin, "DELETE", url, map[string]string{"confirmation": " SG2026 "}, nil); st != http.StatusNoContent {
		t.Fatalf("suppression : %d", st)
	}
	liste = nil
	envoyerJSON(t, admin, "GET", srv.URL+"/api/admin/cliniques", nil, &liste)
	if len(liste) != 0 {
		t.Fatalf("la clinique est encore listée : %+v", liste)
	}
	rangees, _ := filepath.Glob(filepath.Join(filepath.Dir(reg.Chemin("sg2026")), "corbeille", "sg2026-*.db"))
	if len(rangees) != 1 {
		t.Fatalf("fichier dans la corbeille : %v", rangees)
	}
	if _, err := os.Stat(reg.Chemin("sg2026")); !os.IsNotExist(err) {
		t.Fatalf("le fichier est resté à sa place : %v", err)
	}
	if rep := connecter(t, nouveauClient(), srv.URL, "sg2026", "directeur", "direction2026"); rep.StatusCode != http.StatusUnauthorized {
		t.Fatalf("connexion après suppression : %d", rep.StatusCode)
	}
}
