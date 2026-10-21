package serveur

import (
	"net/http"
	"testing"
	"time"
)

func TestPharmacieParLeServeur(t *testing.T) {
	srv, _ := preparer(t)
	acc := connecte(t, srv.URL, "accueil")
	med := connecte(t, srv.URL, "medecin")
	pha := connecte(t, srv.URL, "pharmacien")
	patient := creerJosephine(t, acc, srv.URL)

	// Seul le pharmacien entre dans la pharmacie.
	if st := statut(t, acc, srv.URL+"/api/pharmacie"); st != http.StatusForbidden {
		t.Fatalf("accueil dans la pharmacie : %d", st)
	}
	var ajout struct {
		Ajoutes int `json:"ajoutes"`
	}
	envoyerJSON(t, pha, "POST", srv.URL+"/api/pharmacie/catalogue-de-depart", nil, &ajout)
	if ajout.Ajoutes < 20 {
		t.Fatalf("catalogue de départ : %d", ajout.Ajoutes)
	}
	var produits []struct {
		ID        int64  `json:"id"`
		Code      string `json:"code"`
		Nom       string `json:"nom"`
		Unite     string `json:"unite"`
		PrixVente int64  `json:"prixVente"`
		Stock     int64  `json:"stock"`
	}
	envoyerJSON(t, pha, "GET", srv.URL+"/api/pharmacie/produits?q=AMOX500", nil, &produits)
	amox := produits[0]
	amox.PrixVente = 150
	if st := envoyerJSON(t, pha, "PUT", srv.URL+"/api/pharmacie/produits/"+itoa(amox.ID), map[string]any{
		"code": amox.Code, "nom": amox.Nom, "unite": amox.Unite, "prixVente": 150, "stockSecurite": 30, "actif": true}, nil); st != http.StatusOK {
		t.Fatalf("prix : %d", st)
	}
	peremption := time.Now().AddDate(1, 0, 0).Format(time.DateOnly)
	if st := envoyerJSON(t, pha, "POST", srv.URL+"/api/pharmacie/livraisons", map[string]any{"fournisseur": "Shalina",
		"lignes": []map[string]any{{"produitId": amox.ID, "numero": "L23", "peremption": peremption, "quantite": 100, "prixAchat": 60}}}, nil); st != http.StatusCreated {
		t.Fatalf("livraison : %d", st)
	}

	// Le médecin prescrit.
	var c struct {
		ID int64 `json:"id"`
	}
	envoyerJSON(t, med, "POST", srv.URL+"/api/consultations", map[string]any{"patientId": patient}, &c)
	u := srv.URL + "/api/consultations/" + itoa(c.ID)
	var choix []map[string]any
	envoyerJSON(t, med, "GET", srv.URL+"/api/consultations/produits?q=amox", nil, &choix)
	if len(choix) == 0 || choix[0]["stock"].(float64) != 100 {
		t.Fatalf("produits pour le médecin : %v", choix)
	}
	var o struct {
		ID     int64 `json:"id"`
		Lignes []struct {
			ID int64 `json:"id"`
		} `json:"lignes"`
		Statut string `json:"statut"`
		Total  int64  `json:"total"`
	}
	if st := envoyerJSON(t, med, "PUT", u+"/ordonnance", []map[string]any{
		{"produitId": amox.ID, "posologie": "1 gélule 3 fois par jour", "duree": "7 jours", "quantite": 21},
		{"libelle": "Vitamine C", "posologie": "1 par jour"},
	}, &o); st != http.StatusOK || len(o.Lignes) != 2 {
		t.Fatalf("ordonnance : %d %+v", st, o)
	}
	// Pas encore envoyée : la pharmacie ne la voit pas.
	if st := statut(t, pha, srv.URL+"/api/ordonnances/"+itoa(o.ID)); st != http.StatusNotFound {
		t.Fatalf("ordonnance en rédaction vue par la pharmacie : %d", st)
	}
	if st := statut(t, acc, srv.URL+"/api/ordonnances/"+itoa(o.ID)); st != http.StatusForbidden {
		t.Fatalf("ordonnance vue par l'accueil : %d", st)
	}
	envoyerJSON(t, med, "PUT", u+"/diagnostics", []map[string]any{{"code": "J18.9"}}, nil)
	if st := envoyerJSON(t, med, "POST", u+"/cloture", map[string]bool{"sortir": false}, nil); st != http.StatusNoContent && st != http.StatusOK {
		t.Fatalf("clôture : %d", st)
	}

	// Le pharmacien délivre.
	var tab struct {
		Ordonnances []struct {
			ID     int64  `json:"id"`
			Statut string `json:"statut"`
		} `json:"ordonnances"`
	}
	envoyerJSON(t, pha, "GET", srv.URL+"/api/pharmacie", nil, &tab)
	if len(tab.Ordonnances) != 1 || tab.Ordonnances[0].Statut != "a_delivrer" {
		t.Fatalf("à délivrer : %+v", tab)
	}
	if st := envoyerJSON(t, pha, "POST", srv.URL+"/api/pharmacie/ordonnances/"+itoa(o.ID)+"/delivrance",
		[]map[string]any{{"ligneId": o.Lignes[0].ID, "quantite": 21}}, &o); st != http.StatusOK || o.Statut != "delivree" || o.Total != 3150 {
		t.Fatalf("délivrance : %d %+v", st, o)
	}
	// Vente au comptoir.
	var v struct {
		Total int64 `json:"total"`
	}
	if st := envoyerJSON(t, pha, "POST", srv.URL+"/api/pharmacie/ventes", map[string]any{"client": "Passant",
		"lignes": []map[string]any{{"produitId": amox.ID, "quantite": 10}}}, &v); st != http.StatusCreated || v.Total != 1500 {
		t.Fatalf("vente : %d %+v", st, v)
	}
	var fiche struct {
		Produit struct {
			Stock int64 `json:"stock"`
		} `json:"produit"`
	}
	envoyerJSON(t, pha, "GET", srv.URL+"/api/pharmacie/produits/"+itoa(amox.ID), nil, &fiche)
	if fiche.Produit.Stock != 69 {
		t.Fatalf("stock : %+v", fiche)
	}
}
