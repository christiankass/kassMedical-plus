package serveur

import (
	"net/http"
	"testing"
)

func TestTableauDeBord(t *testing.T) {
	srv, _ := preparer(t)
	var tb struct {
		Mois    string `json:"mois"`
		Monnaie string `json:"monnaie"`
	}
	dir := connecte(t, srv.URL, "directeur")
	if st := envoyerJSON(t, dir, "GET", srv.URL+"/api/statistiques", nil, &tb); st != http.StatusOK || tb.Mois == "" || tb.Monnaie == "" {
		t.Fatalf("directeur : %d %+v", st, tb)
	}
	if s := statut(t, dir, srv.URL+"/api/statistiques?mois=2099-01"); s != http.StatusBadRequest {
		t.Fatalf("mois à venir : %d", s)
	}
	// Les chiffres sont réservés au directeur.
	for _, qui := range []string{"medecin", "caissier", "accueil"} {
		if s := statut(t, connecte(t, srv.URL, qui), srv.URL+"/api/statistiques"); s != http.StatusForbidden {
			t.Fatalf("%s : %d", qui, s)
		}
	}
}
