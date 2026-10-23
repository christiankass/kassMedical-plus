package serveur

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

type litTest struct {
	ID     int64  `json:"id"`
	Nom    string `json:"nom"`
	Statut string `json:"statut"`
	Sejour *struct {
		ID     int64  `json:"id"`
		Numero string `json:"numero"`
	} `json:"sejour"`
}

type carteTest struct {
	Lits     []litTest `json:"lits"`
	Termines []struct {
		Numero     string `json:"numero"`
		ModeSortie string `json:"modeSortie"`
	} `json:"termines"`
	Medecin bool  `json:"medecin"`
	MoiID   int64 `json:"moiId"`
}

func TestHospitalisationParLeServeur(t *testing.T) {
	srv, _ := preparer(t)
	dir := connecte(t, srv.URL, "directeur")
	med := connecte(t, srv.URL, "medecin")
	inf := connecte(t, srv.URL, "infirmier")
	cai := connecte(t, srv.URL, "caissier")

	// Le directeur crée un service et deux lits.
	var rep map[string]any
	if st := envoyerJSON(t, dir, "POST", srv.URL+"/api/parametres/services", map[string]any{"nom": "Médecine interne", "actif": true}, &rep); st != http.StatusCreated {
		t.Fatalf("service : %d %v", st, rep)
	}
	service := rep["id"]
	for _, nom := range []string{"MI-1", "MI-2"} {
		lit := map[string]any{"nom": nom, "chambre": "Chambre 1", "serviceId": service, "prixJour": 25000, "actif": true}
		if st := envoyerJSON(t, dir, "POST", srv.URL+"/api/parametres/lits", lit, &rep); st != http.StatusCreated {
			t.Fatalf("lit %s : %d %v", nom, st, rep)
		}
	}
	patient := creerJosephine(t, connecte(t, srv.URL, "accueil"), srv.URL)

	// Le caissier n'a pas accès au module.
	if st := statut(t, cai, srv.URL+"/api/hospitalisation"); st != http.StatusForbidden {
		t.Fatalf("caissier : %d", st)
	}

	var carte carteTest
	envoyerJSON(t, med, "GET", srv.URL+"/api/hospitalisation", nil, &carte)
	if len(carte.Lits) != 2 || !carte.Medecin || carte.Lits[0].Statut != "libre" {
		t.Fatalf("carte : %+v", carte)
	}
	mi1, mi2 := carte.Lits[0].ID, carte.Lits[1].ID

	// L'infirmier ne peut pas admettre ; le médecin, oui.
	admission := map[string]any{"patientId": patient, "litId": mi1, "medecinId": carte.MoiID, "motif": "Paludisme grave"}
	if st := envoyerJSON(t, inf, "POST", srv.URL+"/api/hospitalisation/sejours", admission, &rep); st != http.StatusForbidden {
		t.Fatalf("admission par l'infirmier : %d %v", st, rep)
	}
	if st := envoyerJSON(t, med, "POST", srv.URL+"/api/hospitalisation/sejours", admission, &rep); st != http.StatusCreated || !strings.HasPrefix(rep["numero"].(string), "H") {
		t.Fatalf("admission : %d %v", st, rep)
	}
	sejour := fmt.Sprint(int64(rep["id"].(float64)))
	if st := envoyerJSON(t, med, "POST", srv.URL+"/api/hospitalisation/sejours", admission, &rep); st != http.StatusBadRequest {
		t.Fatalf("double admission : %d %v", st, rep)
	}

	// Transfert puis sortie.
	if st := envoyerJSON(t, med, "POST", srv.URL+"/api/hospitalisation/sejours/"+sejour+"/transfert",
		map[string]any{"litId": mi2, "motif": "Près de la fenêtre"}, &rep); st != http.StatusOK || rep["lit"] != "MI-2" {
		t.Fatalf("transfert : %d %v", st, rep)
	}
	var detail struct {
		Parcours []struct {
			Lit string `json:"lit"`
		} `json:"parcours"`
	}
	envoyerJSON(t, inf, "GET", srv.URL+"/api/hospitalisation/sejours/"+sejour, nil, &detail)
	if len(detail.Parcours) != 2 {
		t.Fatalf("parcours : %+v", detail)
	}
	if st := envoyerJSON(t, med, "POST", srv.URL+"/api/hospitalisation/sejours/"+sejour+"/sortie",
		map[string]any{"mode": "gueri"}, &rep); st != http.StatusOK || rep["statut"] != "sorti" {
		t.Fatalf("sortie : %d %v", st, rep)
	}

	// L'infirmier remet les deux lits nettoyés « libres ».
	envoyerJSON(t, inf, "GET", srv.URL+"/api/hospitalisation", nil, &carte)
	for _, l := range carte.Lits {
		if l.Statut != "nettoyage" {
			t.Fatalf("le lit %s devrait être en nettoyage : %+v", l.Nom, l)
		}
		if st := envoyerJSON(t, inf, "PUT", srv.URL+fmt.Sprintf("/api/hospitalisation/lits/%d/statut", l.ID),
			map[string]any{"statut": "libre"}, &rep); st != http.StatusOK {
			t.Fatalf("lit libre : %d %v", st, rep)
		}
	}
	envoyerJSON(t, inf, "GET", srv.URL+"/api/hospitalisation", nil, &carte)
	if len(carte.Termines) != 1 || carte.Termines[0].ModeSortie != "gueri" || carte.Medecin {
		t.Fatalf("séjours terminés : %+v", carte)
	}

	// Tout est au journal.
	var journal []struct {
		Action string `json:"action"`
	}
	envoyerJSON(t, dir, "GET", srv.URL+"/api/journal", nil, &journal)
	vus := map[string]bool{}
	for _, e := range journal {
		vus[e.Action] = true
	}
	for _, a := range []string{"admission", "transfert", "sortie_hospitalisation", "etat_lit"} {
		if !vus[a] {
			t.Errorf("action %s absente du journal", a)
		}
	}
}
