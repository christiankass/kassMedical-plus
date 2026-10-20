package serveur

import (
	"net/http"
	"testing"
	"time"
)

func TestFileEtAgendaParLeServeur(t *testing.T) {
	srv, _ := preparer(t)
	acc := connecte(t, srv.URL, "accueil")
	med := connecte(t, srv.URL, "medecin")
	id := creerJosephine(t, acc, srv.URL)

	var ref struct {
		Medecins []struct {
			ID int64 `json:"id"`
		} `json:"medecins"`
		Aujourdhui string `json:"aujourdhui"`
	}
	if st := envoyerJSON(t, acc, "GET", srv.URL+"/api/accueil/references", nil, &ref); st != http.StatusOK || len(ref.Medecins) != 1 {
		t.Fatalf("références : %d %+v", st, ref)
	}
	medecin := ref.Medecins[0].ID

	// Rendez-vous demain à 10 h, puis le même créneau : refusé.
	demain := time.Now().AddDate(0, 0, 1).Format("2006-01-02")
	rdv := map[string]any{"patientId": id, "debut": demain + "T10:00", "duree": 20, "medecinId": medecin, "motif": "Contrôle"}
	if st := envoyerJSON(t, acc, "POST", srv.URL+"/api/accueil/rendez-vous", rdv, nil); st != http.StatusCreated {
		t.Fatalf("rendez-vous : %d", st)
	}
	var e map[string]string
	if st := envoyerJSON(t, acc, "POST", srv.URL+"/api/accueil/rendez-vous", rdv, &e); st != http.StatusBadRequest {
		t.Fatalf("créneau pris : %d %v", st, e)
	}
	var agenda struct {
		RendezVous []map[string]any `json:"rendezVous"`
	}
	envoyerJSON(t, med, "GET", srv.URL+"/api/accueil/agenda?jour="+demain+"&medecinId="+itoa(medecin), nil, &agenda)
	if len(agenda.RendezVous) != 1 {
		t.Fatalf("agenda du médecin : %v", agenda)
	}

	// Arrivée sans rendez-vous, puis le médecin l'appelle et la fait sortir.
	var p map[string]any
	if st := envoyerJSON(t, acc, "POST", srv.URL+"/api/accueil/file", map[string]any{"patientId": id, "medecinId": medecin}, &p); st != http.StatusCreated {
		t.Fatalf("arrivée : %d %v", st, p)
	}
	u := srv.URL + "/api/accueil/file/" + itoa(int64(p["id"].(float64))) + "/statut"
	for _, s := range []string{"consultation", "sorti"} {
		if st := envoyerJSON(t, med, "PUT", u, map[string]string{"statut": s}, nil); st != http.StatusNoContent {
			t.Fatalf("%s : %d", s, st)
		}
	}
	var file struct {
		Passages []map[string]any `json:"passages"`
	}
	envoyerJSON(t, acc, "GET", srv.URL+"/api/accueil/file", nil, &file)
	if len(file.Passages) != 1 || file.Passages[0]["statut"] != "sorti" {
		t.Fatalf("file : %v", file)
	}
	// Le dossier montre le rendez-vous à venir.
	var fiche struct {
		RendezVous []map[string]any `json:"rendezVous"`
	}
	envoyerJSON(t, acc, "GET", srv.URL+"/api/patients/"+itoa(int64(id)), nil, &fiche)
	if len(fiche.RendezVous) != 1 {
		t.Fatalf("prochains rendez-vous du dossier : %v", fiche.RendezVous)
	}
	// Le caissier n'a pas accès à la file.
	if s := statut(t, connecte(t, srv.URL, "caissier"), srv.URL+"/api/accueil/file"); s != http.StatusForbidden {
		t.Fatalf("caissier : %d", s)
	}
}
