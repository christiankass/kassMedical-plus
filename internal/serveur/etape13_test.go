package serveur

import (
	"fmt"
	"net/http"
	"testing"
	"time"
)

func TestSuiviDuSejourParLeServeur(t *testing.T) {
	srv, _ := preparer(t)
	dir := connecte(t, srv.URL, "directeur")
	med := connecte(t, srv.URL, "medecin")
	inf := connecte(t, srv.URL, "infirmier")
	cai := connecte(t, srv.URL, "caissier")

	var rep map[string]any
	envoyerJSON(t, dir, "POST", srv.URL+"/api/parametres/services", map[string]any{"nom": "Maternité", "actif": true}, &rep)
	lit := map[string]any{"nom": "MAT-1", "chambre": "Salle commune", "serviceId": rep["id"], "prixJour": 30000, "actif": true}
	envoyerJSON(t, dir, "POST", srv.URL+"/api/parametres/lits", lit, &rep)
	litID := rep["id"]
	patient := creerJosephine(t, connecte(t, srv.URL, "accueil"), srv.URL)

	var carte carteTest
	envoyerJSON(t, med, "GET", srv.URL+"/api/hospitalisation", nil, &carte)
	if st := envoyerJSON(t, med, "POST", srv.URL+"/api/hospitalisation/sejours",
		map[string]any{"patientId": patient, "litId": litID, "medecinId": carte.MoiID, "motif": "Césarienne programmée"}, &rep); st != http.StatusCreated {
		t.Fatalf("admission : %d %v", st, rep)
	}
	sejour := fmt.Sprint(int64(rep["id"].(float64)))
	base := srv.URL + "/api/hospitalisation/sejours/" + sejour

	// Le traitement : prescrit par le médecin seulement.
	// Commencé hier : le premier jour, les prises d'avant la prescription
	// ne sont pas dues, et l'heure de l'essai importe peu.
	hier := time.Now().AddDate(0, 0, -1).Format(time.DateOnly)
	ligne := map[string]any{"medicament": "Ceftriaxone", "dose": "1 g", "voie": "Intraveineuse (IV)", "horaires": "0h, 12h", "jours": 5, "debut": hier}
	if st := envoyerJSON(t, inf, "POST", base+"/traitement", ligne, &rep); st != http.StatusForbidden {
		t.Fatalf("prescription par l'infirmier : %d", st)
	}
	if st := envoyerJSON(t, med, "POST", base+"/traitement", ligne, &rep); st != http.StatusCreated {
		t.Fatalf("prescription : %d %v", st, rep)
	}
	presc := fmt.Sprint(int64(rep["id"].(float64)))
	jour := rep["debut"].(string)
	if jour != hier {
		t.Fatalf("début : %v", rep)
	}
	if st := envoyerJSON(t, inf, "POST", srv.URL+"/api/hospitalisation/traitement/"+presc+"/prises",
		map[string]any{"jour": jour, "heure": "12:00", "statut": "administre"}, &rep); st != http.StatusOK {
		t.Fatalf("prise : %d %v", st, rep)
	}

	// Le dossier de soins, avec des constantes.
	if st := envoyerJSON(t, inf, "POST", base+"/observations",
		map[string]any{"observation": "Patiente calme", "constantes": map[string]any{"temperature": 37.4, "pouls": 88}}, &rep); st != http.StatusCreated {
		t.Fatalf("observation : %d %v", st, rep)
	}

	// Le compte rendu opératoire et un modèle.
	cr := map[string]any{"dateOperation": time.Now().Format(time.DateOnly), "chirurgienId": carte.MoiID, "indication": "Utérus cicatriciel",
		"acte": "Césarienne", "anesthesie": "Rachianesthésie", "deroulement": "Sans incident."}
	if st := envoyerJSON(t, inf, "POST", base+"/comptes-rendus", cr, &rep); st != http.StatusForbidden {
		t.Fatalf("compte rendu par l'infirmier : %d", st)
	}
	if st := envoyerJSON(t, med, "POST", base+"/comptes-rendus", cr, &rep); st != http.StatusCreated {
		t.Fatalf("compte rendu : %d %v", st, rep)
	}
	cr["suites"] = "Lever à J1"
	if st := envoyerJSON(t, med, "PUT", srv.URL+fmt.Sprintf("/api/hospitalisation/comptes-rendus/%d", int64(rep["id"].(float64))), cr, &rep); st != http.StatusOK || rep["suites"] != "Lever à J1" {
		t.Fatalf("correction : %d %v", st, rep)
	}
	if st := envoyerJSON(t, med, "POST", srv.URL+"/api/hospitalisation/modeles-operatoires",
		map[string]any{"nom": "Césarienne", "acte": "Césarienne", "deroulement": "Incision de Pfannenstiel."}, &rep); st != http.StatusOK {
		t.Fatalf("modèle : %d %v", st, rep)
	}

	var dossier struct {
		Traitement []struct {
			Prises []struct {
				Statut string `json:"statut"`
			} `json:"prises"`
		} `json:"traitement"`
		Observations  []map[string]any `json:"observations"`
		Constantes    []map[string]any `json:"constantes"`
		ComptesRendus []map[string]any `json:"comptesRendus"`
		Modeles       []map[string]any `json:"modeles"`
		Frais         []map[string]any `json:"frais"`
	}
	envoyerJSON(t, inf, "GET", base+"/dossier?jour="+jour, nil, &dossier)
	if len(dossier.Traitement) != 1 || dossier.Traitement[0].Prises[1].Statut != "administre" || len(dossier.Observations) != 1 ||
		len(dossier.Constantes) != 1 || len(dossier.ComptesRendus) != 1 || len(dossier.Modeles) != 1 || len(dossier.Frais) != 1 {
		t.Fatalf("dossier : %+v", dossier)
	}

	// Rien à la caisse avant la sortie ; après, les journées.
	var dette struct {
		Elements []struct {
			Source   string `json:"source"`
			SourceID int64  `json:"sourceId"`
			Total    int64  `json:"total"`
		} `json:"elements"`
	}
	envoyerJSON(t, cai, "GET", srv.URL+fmt.Sprintf("/api/caisse/patients/%d", int64(patient)), nil, &dette)
	for _, e := range dette.Elements {
		if e.Source == "sejour" {
			t.Fatalf("séjour en cours facturable : %+v", dette)
		}
	}
	envoyerJSON(t, med, "POST", base+"/sortie", map[string]any{"mode": "gueri"}, &rep)
	envoyerJSON(t, cai, "GET", srv.URL+fmt.Sprintf("/api/caisse/patients/%d", int64(patient)), nil, &dette)
	var trouve bool
	for _, e := range dette.Elements {
		if e.Source == "sejour" {
			trouve = true
			if e.Total != 30000 {
				t.Fatalf("frais du séjour : %+v", e)
			}
			if st := envoyerJSON(t, cai, "POST", srv.URL+"/api/caisse/factures", map[string]any{"patientId": patient,
				"elements": []map[string]any{{"source": "sejour", "sourceId": e.SourceID}}}, &rep); st != http.StatusCreated {
				t.Fatalf("facture du séjour : %d %v", st, rep)
			}
		}
	}
	if !trouve {
		t.Fatalf("séjour absent de la caisse : %+v", dette)
	}

	// Plus rien ne se modifie après la sortie.
	if st := envoyerJSON(t, inf, "POST", base+"/observations", map[string]any{"soins": "Toilette"}, &rep); st != http.StatusBadRequest {
		t.Fatalf("observation après la sortie : %d", st)
	}
}
