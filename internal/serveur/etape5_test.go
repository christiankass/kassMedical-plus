package serveur

import (
	"net/http"
	"testing"
)

func TestConsultationParLeServeur(t *testing.T) {
	srv, _ := preparer(t)
	acc := connecte(t, srv.URL, "accueil")
	med := connecte(t, srv.URL, "medecin")
	id := creerJosephine(t, acc, srv.URL)

	var ref struct {
		Medecins []struct {
			ID int64 `json:"id"`
		} `json:"medecins"`
	}
	envoyerJSON(t, acc, "GET", srv.URL+"/api/accueil/references", nil, &ref)
	var p map[string]any
	envoyerJSON(t, acc, "POST", srv.URL+"/api/accueil/file", map[string]any{"patientId": id, "medecinId": ref.Medecins[0].ID, "motif": "Toux"}, &p)
	passage := int64(p["id"].(float64))

	// Le médecin voit le patient qui l'attend et ouvre la consultation.
	var tab struct {
		AVoir []map[string]any `json:"aVoir"`
	}
	envoyerJSON(t, med, "GET", srv.URL+"/api/consultations", nil, &tab)
	if len(tab.AVoir) != 1 {
		t.Fatalf("à voir : %v", tab)
	}
	var c struct {
		ID      int64  `json:"id"`
		Plainte string `json:"plainte"`
	}
	if st := envoyerJSON(t, med, "POST", srv.URL+"/api/consultations", map[string]any{"patientId": id, "passageId": passage}, &c); st != http.StatusCreated || c.Plainte != "Toux" {
		t.Fatalf("ouverture : %d %+v", st, c)
	}
	u := srv.URL + "/api/consultations/" + itoa(c.ID)
	if st := envoyerJSON(t, med, "PUT", u, map[string]string{"plainte": "Toux sèche", "examenPhysique": "Râles crépitants"}, nil); st != http.StatusNoContent {
		t.Fatalf("écriture : %d", st)
	}
	var codes []map[string]any
	envoyerJSON(t, med, "GET", srv.URL+"/api/consultations/cim10?q=pneumo", nil, &codes)
	if len(codes) == 0 {
		t.Fatal("recherche CIM-10 vide")
	}
	var e map[string]string
	if st := envoyerJSON(t, med, "POST", u+"/cloture", map[string]bool{"sortir": true}, &e); st != http.StatusBadRequest {
		t.Fatalf("clôture sans diagnostic : %d", st)
	}
	if st := envoyerJSON(t, med, "PUT", u+"/diagnostics", []map[string]any{{"code": "J18.9"}}, nil); st != http.StatusOK {
		t.Fatalf("diagnostics : %d", st)
	}
	if st := envoyerJSON(t, med, "POST", u+"/examens", map[string]any{"type": "imagerie", "code": "RX-THORAX"}, nil); st != http.StatusCreated {
		t.Fatalf("examen : %d", st)
	}
	var lue struct {
		Modifiable bool `json:"modifiable"`
		Contexte   struct {
			Allergies []any `json:"allergies"`
		} `json:"contexte"`
	}
	if st := envoyerJSON(t, med, "GET", u, nil, &lue); st != http.StatusOK || !lue.Modifiable || lue.Contexte.Allergies == nil {
		t.Fatalf("lecture : %d %+v", st, lue)
	}
	if st := envoyerJSON(t, med, "POST", u+"/cloture", map[string]bool{"sortir": true}, nil); st != http.StatusOK {
		t.Fatalf("clôture : %d", st)
	}
	if st := envoyerJSON(t, med, "PUT", u, map[string]string{"plainte": "x"}, &e); st != http.StatusBadRequest {
		t.Fatalf("écriture après clôture : %d", st)
	}

	// Le dossier montre la consultation aux soignants, pas à l'accueil.
	var fiche struct {
		Medical *struct {
			Consultations []map[string]any `json:"consultations"`
		} `json:"medical"`
	}
	envoyerJSON(t, connecte(t, srv.URL, "infirmier"), "GET", srv.URL+"/api/patients/"+itoa(int64(id)), nil, &fiche)
	if fiche.Medical == nil || len(fiche.Medical.Consultations) != 1 || fiche.Medical.Consultations[0]["code"] != "J18.9" {
		t.Fatalf("dossier : %+v", fiche.Medical)
	}

	// Seuls les médecins ont accès au module.
	for _, qui := range []string{"accueil", "infirmier", "caissier"} {
		if s := statut(t, connecte(t, srv.URL, qui), u); s != http.StatusForbidden {
			t.Fatalf("%s : %d", qui, s)
		}
	}
}
