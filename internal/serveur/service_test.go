package serveur

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/christiankass/kassmedical-plus/internal/clinique"
	"github.com/christiankass/kassmedical-plus/internal/plateforme"
)

// En service Windows, personne ne voit le code d'installation : le premier
// administrateur se crée sans code, mais seulement sur l'ordinateur du
// serveur.
func TestInstallationEnServiceSansCode(t *testing.T) {
	dossier := t.TempDir()
	reg, _ := clinique.NouveauRegistre(dossier)
	t.Cleanup(reg.Fermer)
	plat, _ := plateforme.Ouvrir(dossier)
	t.Cleanup(plat.Fermer)
	plat.PreparerInstallation()
	app := &Serveur{Cliniques: reg, Plateforme: plat, Service: true}
	srv := httptest.NewServer(app.Handler())
	t.Cleanup(srv.Close)

	var cfg map[string]any
	envoyerJSON(t, nouveauClient(), "GET", srv.URL+"/api/config", nil, &cfg)
	if cfg["codeRequis"] != false || cfg["service"] != true {
		t.Fatalf("config en service : %v", cfg)
	}
	st := envoyerJSON(t, nouveauClient(), "POST", srv.URL+"/api/installation", map[string]string{
		"identifiant": "christian", "nomComplet": "Christian", "motDePasse": "admin2026"}, nil)
	if st != http.StatusOK && st != http.StatusCreated {
		t.Fatalf("installation sans code sur le serveur : %d", st)
	}

	// Depuis un autre ordinateur du réseau, le code reste exigé.
	r := httptest.NewRequest("POST", "/api/installation", nil)
	r.RemoteAddr = "192.168.1.20:51000"
	if app.sansCode(r) {
		t.Fatal("un autre ordinateur ne doit pas installer sans code")
	}
	if (&Serveur{}).sansCode(httptest.NewRequest("GET", "/", nil)) {
		t.Fatal("hors service, le code est toujours exigé")
	}
}
