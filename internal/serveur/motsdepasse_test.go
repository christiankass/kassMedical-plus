package serveur

import (
	"net/http"
	"testing"
)

// Un directeur qui a oublié son mot de passe : l'administrateur
// kassMedical+ lui en donne un nouveau, puis le directeur le change.
func TestMotDePasseOublie(t *testing.T) {
	srv, _, code := plateformeDeTest(t)
	admin := installer(t, srv, code)
	creerCliniqueTest(t, srv, admin)

	dir := nouveauClient()
	connecter(t, dir, srv.URL, "sainte-grace", "directeur", "direction2026")

	var comptes []map[string]any
	if st := envoyerJSON(t, admin, "GET", srv.URL+"/api/admin/cliniques/sainte-grace/comptes", nil, &comptes); st != http.StatusOK || len(comptes) != 1 {
		t.Fatalf("comptes : statut %d %v", st, comptes)
	}
	id := int64(comptes[0]["id"].(float64))
	url := srv.URL + "/api/admin/cliniques/sainte-grace/comptes/" + itoa(id) + "/mot-de-passe"

	// Mot de passe trop faible : refusé.
	if st := envoyerJSON(t, admin, "POST", url, map[string]string{"motDePasse": "court"}, nil); st != http.StatusBadRequest {
		t.Fatalf("mot de passe faible : statut %d", st)
	}
	// Une session de clinique n'a pas accès à cette page.
	if st := envoyerJSON(t, dir, "POST", url, map[string]string{"motDePasse": "nouveau2026"}, nil); st != http.StatusUnauthorized {
		t.Fatalf("directeur sur l'espace admin : statut %d", st)
	}
	if st := envoyerJSON(t, admin, "POST", url, map[string]string{"motDePasse": "nouveau2026"}, nil); st != http.StatusNoContent {
		t.Fatalf("réinitialisation : statut %d", st)
	}
	// L'ancienne session du directeur est fermée, l'ancien mot de passe refusé.
	if s := statut(t, dir, srv.URL+"/api/moi"); s != http.StatusUnauthorized {
		t.Fatalf("ancienne session : %d", s)
	}
	if rep := connecter(t, nouveauClient(), srv.URL, "sainte-grace", "directeur", "direction2026"); rep.StatusCode != http.StatusUnauthorized {
		t.Fatalf("ancien mot de passe : %d", rep.StatusCode)
	}
	dir = nouveauClient()
	if rep := connecter(t, dir, srv.URL, "sainte-grace", "directeur", "nouveau2026"); rep.StatusCode != http.StatusOK {
		t.Fatalf("nouveau mot de passe : %d", rep.StatusCode)
	}

	// Le directeur choisit ensuite son propre mot de passe.
	if st := envoyerJSON(t, dir, "PUT", srv.URL+"/api/mot-de-passe", map[string]string{"actuel": "faux", "nouveau": "secret2026"}, nil); st != http.StatusBadRequest {
		t.Fatalf("actuel faux : statut %d", st)
	}
	if st := envoyerJSON(t, dir, "PUT", srv.URL+"/api/mot-de-passe", map[string]string{"actuel": "nouveau2026", "nouveau": "secret2026"}, nil); st != http.StatusNoContent {
		t.Fatalf("changement : statut %d", st)
	}
	// Il reste connecté sur ce poste.
	if s := statut(t, dir, srv.URL+"/api/moi"); s != http.StatusOK {
		t.Fatalf("session après changement : %d", s)
	}
	if rep := connecter(t, nouveauClient(), srv.URL, "sainte-grace", "directeur", "secret2026"); rep.StatusCode != http.StatusOK {
		t.Fatalf("mot de passe choisi : %d", rep.StatusCode)
	}

	// L'administrateur change aussi le sien.
	if st := envoyerJSON(t, admin, "PUT", srv.URL+"/api/admin/mot-de-passe", map[string]string{"actuel": "admin2026", "nouveau": "plateforme2026"}, nil); st != http.StatusOK {
		t.Fatalf("mot de passe admin : statut %d", st)
	}
	if s := statut(t, admin, srv.URL+"/api/admin/moi"); s != http.StatusOK {
		t.Fatalf("session admin après changement : %d", s)
	}
	if st := envoyerJSON(t, nouveauClient(), "POST", srv.URL+"/api/admin/connexion", map[string]string{"identifiant": "christian", "motDePasse": "plateforme2026"}, nil); st != http.StatusOK {
		t.Fatalf("connexion admin : statut %d", st)
	}
}
