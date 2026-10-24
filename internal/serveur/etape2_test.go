package serveur

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"testing"

	"github.com/christiankass/kassmedical-plus/internal/clinique"
	"github.com/christiankass/kassmedical-plus/internal/demo"
	"github.com/christiankass/kassmedical-plus/internal/plateforme"
)

// plateformeDeTest démarre un serveur sans aucune clinique, comme au tout
// premier lancement, et renvoie le code d'installation annoncé.
func plateformeDeTest(t *testing.T) (*httptest.Server, *clinique.Registre, string) {
	t.Helper()
	dossier := t.TempDir()
	reg, err := clinique.NouveauRegistre(dossier)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(reg.Fermer)
	plat, err := plateforme.Ouvrir(dossier)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(plat.Fermer)
	var code string
	plat.Annoncer = func(c string) { code = c }
	if err := plat.PreparerInstallation(); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer((&Serveur{Cliniques: reg, Plateforme: plat}).Handler())
	t.Cleanup(srv.Close)
	return srv, reg, code
}

// envoyerJSON fait une requête JSON et décode la réponse dans rep (si non nil).
func envoyerJSON(t *testing.T, c *http.Client, methode, url string, corps any, rep any) int {
	t.Helper()
	b, _ := json.Marshal(corps)
	req, _ := http.NewRequest(methode, url, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	r, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	if rep != nil {
		donnees, _ := io.ReadAll(r.Body)
		json.Unmarshal(donnees, rep)
	}
	return r.StatusCode
}

func nouveauClient() *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar}
}

func installer(t *testing.T, srv *httptest.Server, code string) *http.Client {
	t.Helper()
	admin := nouveauClient()
	st := envoyerJSON(t, admin, "POST", srv.URL+"/api/installation", map[string]string{
		"code": code, "identifiant": "christian", "nomComplet": "Christian Kalambayi", "motDePasse": "admin2026"}, nil)
	if st != http.StatusOK {
		t.Fatalf("installation : statut %d", st)
	}
	return admin
}

var pngMinimal = "\x89PNG\r\n\x1a\nlogo"

func creerCliniqueTest(t *testing.T, srv *httptest.Server, admin *http.Client) {
	t.Helper()
	var rep map[string]any
	st := envoyerJSON(t, admin, "POST", srv.URL+"/api/admin/cliniques", map[string]any{
		"code": " SG2026 ", "nom": "Clinique Sainte-Grâce", "pays": "CD",
		"logo":      base64.StdEncoding.EncodeToString([]byte(pngMinimal)),
		"directeur": map[string]string{"identifiant": "directeur", "nomComplet": "Dr Mbuyi", "motDePasse": "direction2026"},
	}, &rep)
	if st != http.StatusCreated {
		t.Fatalf("création de la clinique : statut %d %v", st, rep)
	}
	if rep["monnaie"] != "CDF" || rep["monnaieSecondaire"] != "USD" || rep["logo"] != true {
		t.Fatalf("clinique créée : %v", rep)
	}
}

func TestInstallationExigeLeCode(t *testing.T) {
	srv, _, code := plateformeDeTest(t)
	var cfg map[string]any
	envoyerJSON(t, nouveauClient(), "GET", srv.URL+"/api/config", nil, &cfg)
	if cfg["installation"] != true {
		t.Fatalf("config avant installation : %v", cfg)
	}
	st := envoyerJSON(t, nouveauClient(), "POST", srv.URL+"/api/installation", map[string]string{
		"code": "999-999x", "identifiant": "pirate", "nomComplet": "Pirate", "motDePasse": "pirate2026"}, nil)
	if st != http.StatusForbidden {
		t.Fatalf("faux code : statut %d, attendu 403", st)
	}
	admin := installer(t, srv, code)
	if s := statut(t, admin, srv.URL+"/api/admin/moi"); s != http.StatusOK {
		t.Fatalf("admin connecté après installation : %d", s)
	}
	// Une deuxième installation est refusée, même avec le bon code.
	st = envoyerJSON(t, nouveauClient(), "POST", srv.URL+"/api/installation", map[string]string{
		"code": code, "identifiant": "autre", "nomComplet": "Autre", "motDePasse": "autre2026"}, nil)
	if st != http.StatusConflict {
		t.Fatalf("deuxième installation : statut %d, attendu 409", st)
	}
	envoyerJSON(t, nouveauClient(), "GET", srv.URL+"/api/config", nil, &cfg)
	if cfg["installation"] != false {
		t.Fatalf("config après installation : %v", cfg)
	}
}

func TestAdminCreeUneClinique(t *testing.T) {
	srv, reg, code := plateformeDeTest(t)
	admin := installer(t, srv, code)
	creerCliniqueTest(t, srv, admin)

	// Le directeur se connecte dans sa nouvelle clinique.
	dir := nouveauClient()
	if rep := connecter(t, dir, srv.URL, "sg2026", "directeur", "direction2026"); rep.StatusCode != http.StatusOK {
		t.Fatalf("connexion du directeur : %d", rep.StatusCode)
	}
	// Le logo est servi à l'écran de connexion.
	if s := statut(t, nouveauClient(), srv.URL+"/api/logo/sg2026"); s != http.StatusOK {
		t.Fatalf("logo : %d", s)
	}
	// Code déjà pris : refusé, sans rien abîmer.
	st := envoyerJSON(t, admin, "POST", srv.URL+"/api/admin/cliniques", map[string]any{
		"code": "sg2026", "nom": "Doublon", "pays": "CD",
		"directeur": map[string]string{"identifiant": "x", "nomComplet": "X", "motDePasse": "x2026xxxx"}}, nil)
	if st != http.StatusConflict {
		t.Fatalf("code en double : statut %d, attendu 409", st)
	}
	// Le code doit mêler lettres et chiffres (choix de christian, 24/10/2026).
	for _, mauvais := range []string{"bonberger", "2026", "bb-2026", "b2", "bb2026bb2026x", "bé2026"} {
		st := envoyerJSON(t, admin, "POST", srv.URL+"/api/admin/cliniques", map[string]any{
			"code": mauvais, "nom": "Essai", "pays": "CD",
			"directeur": map[string]string{"identifiant": "dir", "nomComplet": "Dir", "motDePasse": "direction2026"}}, nil)
		if st != http.StatusBadRequest {
			t.Fatalf("code %q : statut %d, attendu 400", mauvais, st)
		}
	}
	// Logo invalide : la clinique n'est pas créée du tout.
	st = envoyerJSON(t, admin, "POST", srv.URL+"/api/admin/cliniques", map[string]any{
		"code": "rt2026", "nom": "Ratée", "pays": "SN", "logo": base64.StdEncoding.EncodeToString([]byte("pas une image")),
		"directeur": map[string]string{"identifiant": "dir", "nomComplet": "Dir", "motDePasse": "direction2026"}}, nil)
	if st != http.StatusBadRequest {
		t.Fatalf("logo invalide : statut %d, attendu 400", st)
	}
	if codes, _ := reg.Codes(); len(codes) != 1 {
		t.Fatalf("cliniques après échec : %v", codes)
	}
	var fiches []map[string]any
	envoyerJSON(t, admin, "GET", srv.URL+"/api/admin/cliniques", nil, &fiches)
	if len(fiches) != 1 || fiches[0]["nom"] != "Clinique Sainte-Grâce" || fiches[0]["comptes"] != float64(1) {
		t.Fatalf("liste des cliniques : %v", fiches)
	}
}

// Les deux espaces sont étanches : une session de clinique n'ouvre pas
// l'espace administrateur, et l'administrateur n'a aucune session de clinique.
func TestEspacesSepares(t *testing.T) {
	srv, _, code := plateformeDeTest(t)
	admin := installer(t, srv, code)
	creerCliniqueTest(t, srv, admin)
	dir := nouveauClient()
	connecter(t, dir, srv.URL, "sg2026", "directeur", "direction2026")
	if s := statut(t, dir, srv.URL+"/api/admin/cliniques"); s != http.StatusUnauthorized {
		t.Fatalf("directeur sur l'espace admin : %d", s)
	}
	for _, chemin := range []string{"/api/moi", "/api/parametres", "/api/journal"} {
		if s := statut(t, admin, srv.URL+chemin); s != http.StatusUnauthorized {
			t.Fatalf("admin sur %s : %d", chemin, s)
		}
	}
	// L'identifiant de l'admin n'existe pas dans la clinique.
	if rep := connecter(t, nouveauClient(), srv.URL, "sg2026", "christian", "admin2026"); rep.StatusCode != http.StatusUnauthorized {
		t.Fatalf("admin dans la clinique : %d", rep.StatusCode)
	}
}

func TestDirecteurParametreSaClinique(t *testing.T) {
	srv, _, code := plateformeDeTest(t)
	admin := installer(t, srv, code)
	creerCliniqueTest(t, srv, admin)
	dir := nouveauClient()
	connecter(t, dir, srv.URL, "sg2026", "directeur", "direction2026")
	u := srv.URL + "/api/parametres"

	if st := envoyerJSON(t, dir, "PUT", u+"/clinique", map[string]string{
		"nom": "Clinique Sainte-Grâce", "adresse": "Av. de la Paix 12, Gombe", "telephone": "+243 81 000 0000"}, nil); st != http.StatusNoContent {
		t.Fatalf("coordonnées : %d", st)
	}
	var cree map[string]int64
	if st := envoyerJSON(t, dir, "POST", u+"/services", map[string]any{"nom": "Médecine générale", "actif": true}, &cree); st != http.StatusCreated {
		t.Fatalf("service : %d", st)
	}
	svc := cree["id"]
	if st := envoyerJSON(t, dir, "POST", u+"/services", map[string]any{"nom": "MEDECINE generale", "actif": true}, nil); st != http.StatusBadRequest {
		t.Fatalf("service en double : %d", st)
	}
	if st := envoyerJSON(t, dir, "POST", u+"/salles", map[string]any{"nom": "Cabinet 1", "serviceId": svc, "actif": true}, nil); st != http.StatusCreated {
		t.Fatalf("salle : %d", st)
	}
	if st := envoyerJSON(t, dir, "POST", u+"/types-consultation", map[string]any{"nom": "Consultation générale", "serviceId": svc, "prix": 15000, "actif": true}, &cree); st != http.StatusCreated {
		t.Fatalf("type de consultation : %d", st)
	}
	if st := envoyerJSON(t, dir, "PUT", u+"/types-consultation/"+itoa(cree["id"]), map[string]any{"nom": "Consultation générale", "prix": 20000, "actif": true}, nil); st != http.StatusOK {
		t.Fatalf("changement de prix : %d", st)
	}
	if st := envoyerJSON(t, dir, "POST", u+"/organismes", map[string]any{"nom": "Mutuelle des enseignants", "type": "mutuelle", "tauxPriseEnCharge": 80, "actif": true}, nil); st != http.StatusCreated {
		t.Fatalf("organisme : %d", st)
	}
	if st := envoyerJSON(t, dir, "POST", u+"/inconnue", map[string]any{"nom": "x"}, nil); st != http.StatusNotFound {
		t.Fatalf("liste inconnue : %d", st)
	}

	// Comptes du personnel.
	if st := envoyerJSON(t, dir, "POST", u+"/personnel", map[string]any{
		"identifiant": "accueil1", "nomComplet": "A. Mukendi", "role": "accueil", "motDePasse": "accueil2026"}, &cree); st != http.StatusCreated {
		t.Fatalf("création de compte : %d", st)
	}
	accueil := cree["id"]
	for _, role := range []string{"administrateur", "patient", "chef"} {
		if st := envoyerJSON(t, dir, "POST", u+"/personnel", map[string]any{
			"identifiant": "x" + role, "nomComplet": "X", "role": role, "motDePasse": "xxxx2026"}, nil); st != http.StatusBadRequest {
			t.Fatalf("rôle %s accepté : %d", role, st)
		}
	}
	acc := nouveauClient()
	if rep := connecter(t, acc, srv.URL, "sg2026", "accueil1", "accueil2026"); rep.StatusCode != http.StatusOK {
		t.Fatalf("connexion du nouveau compte : %d", rep.StatusCode)
	}
	// L'accueil n'ouvre pas les paramètres.
	if s := statut(t, acc, u); s != http.StatusForbidden {
		t.Fatalf("accueil sur les paramètres : %d", s)
	}
	// Désactiver le compte le déconnecte aussitôt.
	if st := envoyerJSON(t, dir, "PUT", u+"/personnel/"+itoa(accueil), map[string]any{"nomComplet": "A. Mukendi", "role": "accueil", "actif": false}, nil); st != http.StatusNoContent {
		t.Fatalf("désactivation : %d", st)
	}
	if s := statut(t, acc, srv.URL+"/api/moi"); s != http.StatusUnauthorized {
		t.Fatalf("compte désactivé encore connecté : %d", s)
	}
	// Le directeur ne peut pas se désactiver lui-même.
	var moi struct {
		Utilisateur struct{ ID int64 } `json:"utilisateur"`
	}
	envoyerJSON(t, dir, "GET", srv.URL+"/api/moi", nil, &moi)
	if st := envoyerJSON(t, dir, "PUT", u+"/personnel/"+itoa(moi.Utilisateur.ID), map[string]any{"nomComplet": "Dr Mbuyi", "role": "directeur", "actif": false}, nil); st != http.StatusBadRequest {
		t.Fatalf("auto-désactivation : %d", st)
	}
	// Les mots de passe se gèrent dans l'espace administrateur, pas ici.
	if st := envoyerJSON(t, dir, "POST", u+"/personnel/"+itoa(accueil)+"/mot-de-passe", map[string]string{"motDePasse": "nouveau2026"}, nil); st == http.StatusNoContent {
		t.Fatalf("le directeur ne doit plus changer de mot de passe : %d", st)
	}

	var tout struct {
		Parametres struct {
			Clinique          map[string]any   `json:"clinique"`
			Services          []map[string]any `json:"services"`
			TypesConsultation []map[string]any `json:"typesConsultation"`
			Organismes        []map[string]any `json:"organismes"`
		} `json:"parametres"`
		Personnel []map[string]any `json:"personnel"`
	}
	envoyerJSON(t, dir, "GET", u, nil, &tout)
	p := tout.Parametres
	if p.Clinique["adresse"] == "" || len(p.Services) != 1 || p.TypesConsultation[0]["prix"] != float64(20000) ||
		len(p.Organismes) != 1 || len(tout.Personnel) != 2 {
		t.Fatalf("paramétrage relu : %+v", tout)
	}
}

func TestDemoToujoursUtilisable(t *testing.T) {
	srv, _ := preparer(t)
	c := client(t)
	if rep := connecter(t, c, srv.URL, demo.Code, "directeur", demo.MotDePasse); rep.StatusCode != http.StatusOK {
		t.Fatalf("connexion démo : %d", rep.StatusCode)
	}
	if s := statut(t, c, srv.URL+"/api/parametres"); s != http.StatusOK {
		t.Fatalf("paramètres démo : %d", s)
	}
}
