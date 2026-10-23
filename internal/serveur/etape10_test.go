package serveur

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/christiankass/kassmedical-plus/internal/tableur"
)

type rapportTest struct {
	Essai    bool   `json:"essai"`
	Lignes   int    `json:"lignes"`
	Importes int    `json:"importes"`
	Doublons int    `json:"doublons"`
	Erreurs  int    `json:"erreurs"`
	Details  string `json:"details"`
}

func envoyerFichierTest(t *testing.T, c *http.Client, url, typ string, contenu []byte, rep any) int {
	t.Helper()
	r, err := c.Post(url, typ, bytes.NewReader(contenu))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	if rep != nil {
		json.NewDecoder(r.Body).Decode(rep)
	}
	return r.StatusCode
}

func TestImportParLeServeur(t *testing.T) {
	srv, _ := preparer(t)
	dir := connecte(t, srv.URL, "directeur")
	acc := connecte(t, srv.URL, "accueil")
	pha := connecte(t, srv.URL, "pharmacien")
	xlsx := "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

	// Le modèle se télécharge et se relit.
	r, err := dir.Get(srv.URL + "/api/parametres/import/patients/modele")
	if err != nil || r.StatusCode != http.StatusOK {
		t.Fatalf("modèle : %v %v", r, err)
	}
	modele, _ := io.ReadAll(r.Body)
	r.Body.Close()
	if l, err := tableur.Lire(modele); err != nil || l[0][0] != "Ancien numéro" || len(l) != 3 {
		t.Fatalf("modèle relu : %q %v", l, err)
	}

	// Le modèle lui-même s'importe : essai, puis import.
	url := srv.URL + "/api/parametres/import/patients?nom=modele.xlsx"
	var rap rapportTest
	if st := envoyerFichierTest(t, dir, url+"&essai=1", xlsx, modele, &rap); st != http.StatusOK || !rap.Essai || rap.Importes != 2 {
		t.Fatalf("essai : %d %+v", st, rap)
	}
	if st := envoyerFichierTest(t, dir, url, xlsx, modele, &rap); st != http.StatusOK || rap.Essai || rap.Importes != 2 || !strings.Contains(rap.Details, "-00001 à ") {
		t.Fatalf("import : %d %+v", st, rap)
	}
	// L'accueil retrouve le patient par son ancien numéro.
	var trouves []struct {
		NomComplet string `json:"nomComplet"`
	}
	envoyerJSON(t, acc, "GET", srv.URL+"/api/patients?q=PS-0412", nil, &trouves)
	if len(trouves) != 1 || trouves[0].NomComplet != "MBUYI KALONJI Grâce" {
		t.Fatalf("recherche par ancien numéro : %+v", trouves)
	}
	// Le même fichier une seconde fois : tout est reconnu.
	envoyerFichierTest(t, dir, url, xlsx, modele, &rap)
	if rap.Importes != 0 || rap.Doublons != 2 {
		t.Fatalf("réimport : %+v", rap)
	}

	// Le stock, en CSV.
	csv := "Produit;Dosage;Quantité;Lot;Péremption;Prix de vente\nParacétamol;500 mg;1000;L1;12/2030;100\n"
	if st := envoyerFichierTest(t, dir, srv.URL+"/api/parametres/import/stock?nom=stock.csv", "text/csv", []byte(csv), &rap); st != http.StatusOK || rap.Importes != 1 {
		t.Fatalf("stock : %d %+v", st, rap)
	}
	var produits []struct {
		Nom   string `json:"nom"`
		Stock int64  `json:"stock"`
	}
	envoyerJSON(t, pha, "GET", srv.URL+"/api/pharmacie/produits", nil, &produits)
	if len(produits) != 1 || produits[0].Stock != 1000 {
		t.Fatalf("stock importé : %+v", produits)
	}

	// Refus : un formulaire, un fichier illisible, un autre rôle.
	if st := envoyerFichierTest(t, dir, url, "application/x-www-form-urlencoded", []byte("a=b"), nil); st != http.StatusUnsupportedMediaType {
		t.Fatalf("formulaire : %d", st)
	}
	var e struct {
		Erreur string `json:"erreur"`
	}
	if st := envoyerFichierTest(t, dir, url, xlsx, []byte("PK\x03\x04pas un zip"), &e); st != http.StatusBadRequest || !strings.Contains(e.Erreur, "Excel") {
		t.Fatalf("fichier illisible : %d %+v", st, e)
	}
	if st := envoyerFichierTest(t, acc, url, xlsx, modele, nil); st != http.StatusForbidden {
		t.Fatalf("import par l'accueil : %d", st)
	}

	// Le journal garde la trace des deux imports.
	var journal []struct {
		Action  string `json:"action"`
		Details string `json:"details"`
	}
	envoyerJSON(t, dir, "GET", srv.URL+"/api/journal", nil, &journal)
	vus := map[string]bool{}
	for _, j := range journal {
		vus[j.Action] = true
	}
	if !vus["import_patients"] || !vus["import_stock"] {
		t.Fatalf("journal : %+v", journal)
	}
}
