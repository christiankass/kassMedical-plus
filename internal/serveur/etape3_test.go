package serveur

import (
	"bytes"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/christiankass/kassmedical-plus/internal/demo"
)

// connecte renvoie un client connecté à la clinique de démonstration.
func connecte(t *testing.T, url, identifiant string) *http.Client {
	t.Helper()
	c := client(t)
	if rep := connecter(t, c, url, demo.Code, identifiant, demo.MotDePasse); rep.StatusCode != http.StatusOK {
		t.Fatalf("connexion de %s : %d", identifiant, rep.StatusCode)
	}
	return c
}

var josephine = map[string]any{
	"nom": "Mbuyi", "postNom": "Kalenga", "prenom": "Joséphine", "sexe": "F",
	"dateNaissance": "1988-04-12", "telephone1": "+243 81 234 5678", "ville": "Kinshasa",
}

func creerJosephine(t *testing.T, c *http.Client, url string) float64 {
	t.Helper()
	var rep map[string]any
	if st := envoyerJSON(t, c, "POST", url+"/api/patients", josephine, &rep); st != http.StatusCreated {
		t.Fatalf("création du patient : %d %v", st, rep)
	}
	return rep["id"].(float64)
}

func TestAccueilCreeEtCherche(t *testing.T) {
	srv, _ := preparer(t)
	acc := connecte(t, srv.URL, "accueil")
	creerJosephine(t, acc, srv.URL)

	// Le même patient une deuxième fois : 409 avec la liste des doublons.
	var rep map[string]any
	if st := envoyerJSON(t, acc, "POST", srv.URL+"/api/patients", josephine, &rep); st != http.StatusConflict {
		t.Fatalf("doublon : %d", st)
	}
	if d, _ := rep["doublons"].([]any); len(d) != 1 {
		t.Fatalf("doublons : %v", rep)
	}
	// Recherche par numéro de téléphone (format local).
	var liste []map[string]any
	envoyerJSON(t, acc, "GET", srv.URL+"/api/patients?q=0812345678", nil, &liste)
	if len(liste) != 1 || liste[0]["nomComplet"] != "MBUYI Kalenga Joséphine" {
		t.Fatalf("recherche : %v", liste)
	}
	// Le caissier n'a pas accès au module.
	if s := statut(t, connecte(t, srv.URL, "caissier"), srv.URL+"/api/patients"); s != http.StatusForbidden {
		t.Fatalf("caissier : %d", s)
	}
}

// Le secrétariat ne reçoit jamais la partie médicale, et ne peut rien y écrire.
func TestAccueilNeVoitPasLeMedical(t *testing.T) {
	srv, _ := preparer(t)
	acc := connecte(t, srv.URL, "accueil")
	id := creerJosephine(t, acc, srv.URL)
	u := srv.URL + "/api/patients/" + itoa(int64(id))

	var fiche map[string]any
	if st := envoyerJSON(t, acc, "GET", u, nil, &fiche); st != http.StatusOK {
		t.Fatalf("lecture : %d", st)
	}
	if _, ok := fiche["medical"]; ok {
		t.Fatal("l'accueil a reçu la partie médicale")
	}
	for chemin, corps := range map[string]any{
		"/constantes": map[string]any{"temperature": 37},
		"/allergies":  map[string]any{"substance": "Pénicilline", "gravite": "severe"},
	} {
		if st := envoyerJSON(t, acc, "POST", u+chemin, corps, nil); st != http.StatusForbidden {
			t.Fatalf("accueil %s : %d", chemin, st)
		}
	}
	if st := envoyerJSON(t, acc, "PUT", u+"/medical", map[string]any{"groupeSanguin": "O+"}, nil); st != http.StatusForbidden {
		t.Fatalf("accueil antécédents : %d", st)
	}
	if st := envoyerDocument(t, acc, u, "application/pdf", "%PDF-1.4 test"); st != http.StatusForbidden {
		t.Fatalf("accueil document : %d", st)
	}
}

func TestSoignantsRemplissentLeDossier(t *testing.T) {
	srv, _ := preparer(t)
	id := creerJosephine(t, connecte(t, srv.URL, "accueil"), srv.URL)
	u := srv.URL + "/api/patients/" + itoa(int64(id))
	inf := connecte(t, srv.URL, "infirmier")
	med := connecte(t, srv.URL, "medecin")

	// L'infirmier saisit les constantes et une allergie...
	var c map[string]any
	if st := envoyerJSON(t, inf, "POST", u+"/constantes", map[string]any{
		"temperature": 39.2, "tensionSystolique": 150, "tensionDiastolique": 95, "poids": 70, "taille": 165}, &c); st != http.StatusCreated {
		t.Fatalf("constantes : %d %v", st, c)
	}
	if an := c["anomalies"].(map[string]any); an["temperature"] != "haut" || an["tensionSystolique"] != "haut" {
		t.Fatalf("anomalies : %v", c)
	}
	if st := envoyerJSON(t, inf, "POST", u+"/constantes", map[string]any{"temperature": 93}, nil); st != http.StatusBadRequest {
		t.Fatalf("température impossible : %d", st)
	}
	if st := envoyerJSON(t, inf, "POST", u+"/allergies", map[string]any{"substance": "Pénicilline", "gravite": "severe"}, nil); st != http.StatusCreated {
		t.Fatalf("allergie : %d", st)
	}
	// ... mais pas les antécédents : c'est le médecin.
	if st := envoyerJSON(t, inf, "PUT", u+"/medical", map[string]any{"groupeSanguin": "O+"}, nil); st != http.StatusForbidden {
		t.Fatalf("infirmier antécédents : %d", st)
	}
	if st := envoyerJSON(t, med, "PUT", u+"/medical", map[string]any{"groupeSanguin": "O+", "antecedentsMedicaux": "HTA"}, nil); st != http.StatusNoContent {
		t.Fatalf("médecin antécédents : %d", st)
	}
	// Un document joint, puis relu.
	if st := envoyerDocument(t, med, u, "application/pdf", "%PDF-1.4 compte rendu"); st != http.StatusCreated {
		t.Fatalf("document : %d", st)
	}
	var fiche struct {
		Medical struct {
			Infos      map[string]any   `json:"infos"`
			Allergies  []map[string]any `json:"allergies"`
			Constantes []map[string]any `json:"constantes"`
			Documents  []map[string]any `json:"documents"`
		} `json:"medical"`
	}
	envoyerJSON(t, med, "GET", u, nil, &fiche)
	m := fiche.Medical
	if m.Infos["groupeSanguin"] != "O+" || len(m.Allergies) != 1 || len(m.Constantes) != 1 || len(m.Documents) != 1 {
		t.Fatalf("dossier médical : %+v", m)
	}
	rep, err := med.Get(u + "/documents/" + itoa(int64(m.Documents[0]["id"].(float64))))
	if err != nil {
		t.Fatal(err)
	}
	contenu, _ := io.ReadAll(rep.Body)
	rep.Body.Close()
	if rep.Header.Get("Content-Type") != "application/pdf" || !strings.HasPrefix(string(contenu), "%PDF") ||
		!strings.Contains(rep.Header.Get("Content-Security-Policy"), "default-src 'none'") {
		t.Fatalf("lecture du document : %s %v", contenu, rep.Header)
	}
	// Un document d'un autre patient n'est pas lisible par cette adresse.
	if s := statut(t, med, srv.URL+"/api/patients/999/documents/1"); s != http.StatusNotFound {
		t.Fatalf("document d'un autre dossier : %d", s)
	}
}

func TestEnvoiDocumentParFormulaireRefuse(t *testing.T) {
	srv, _ := preparer(t)
	med := connecte(t, srv.URL, "medecin")
	id := creerJosephine(t, med, srv.URL)
	u := srv.URL + "/api/patients/" + itoa(int64(id))
	if st := envoyerDocument(t, med, u, "multipart/form-data; boundary=x", "%PDF-1.4"); st != http.StatusUnsupportedMediaType {
		t.Fatalf("envoi par formulaire : %d", st)
	}
	if st := envoyerDocument(t, med, u, "application/pdf", "MZ pas un pdf"); st != http.StatusBadRequest {
		t.Fatalf("faux PDF : %d", st)
	}
}

func envoyerDocument(t *testing.T, c *http.Client, u, typ, contenu string) int {
	t.Helper()
	req, _ := http.NewRequest("POST", u+"/documents?nom=compte-rendu.pdf", bytes.NewReader([]byte(contenu)))
	req.Header.Set("Content-Type", typ)
	rep, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	rep.Body.Close()
	return rep.StatusCode
}
