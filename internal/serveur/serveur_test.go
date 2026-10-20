package serveur

import (
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/christiankass/kassmedical-plus/internal/audit"
	"github.com/christiankass/kassmedical-plus/internal/auth"
	"github.com/christiankass/kassmedical-plus/internal/clinique"
	"github.com/christiankass/kassmedical-plus/internal/demo"
	"github.com/christiankass/kassmedical-plus/internal/plateforme"
	"github.com/christiankass/kassmedical-plus/internal/roles"
)

func preparer(t *testing.T) (*httptest.Server, *clinique.Registre) {
	t.Helper()
	reg, err := clinique.NouveauRegistre(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(reg.Fermer)
	if err := demo.Creer(reg); err != nil {
		t.Fatal(err)
	}
	plat, err := plateforme.Ouvrir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(plat.Fermer)
	srv := httptest.NewServer((&Serveur{Cliniques: reg, Plateforme: plat}).Handler())
	t.Cleanup(srv.Close)
	return srv, reg
}

func client(t *testing.T) *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar}
}

func connecter(t *testing.T, c *http.Client, url, code, identifiant, mdp string) *http.Response {
	t.Helper()
	corps := `{"clinique":"` + code + `","identifiant":"` + identifiant + `","motDePasse":"` + mdp + `"}`
	rep, err := c.Post(url+"/api/connexion", "application/json", strings.NewReader(corps))
	if err != nil {
		t.Fatal(err)
	}
	rep.Body.Close()
	return rep
}

func statut(t *testing.T, c *http.Client, url string) int {
	t.Helper()
	rep, err := c.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	rep.Body.Close()
	return rep.StatusCode
}

func TestSansConnexionToutEstRefuse(t *testing.T) {
	srv, _ := preparer(t)
	c := client(t)
	for _, chemin := range []string{"/api/moi", "/api/modules/patients", "/api/journal"} {
		if s := statut(t, c, srv.URL+chemin); s != http.StatusUnauthorized {
			t.Errorf("%s : statut %d, attendu 401", chemin, s)
		}
	}
}

func TestMauvaisMotDePasse(t *testing.T) {
	srv, _ := preparer(t)
	c := client(t)
	if rep := connecter(t, c, srv.URL, "demo", "medecin", "mauvais123"); rep.StatusCode != http.StatusUnauthorized {
		t.Fatalf("statut %d, attendu 401", rep.StatusCode)
	}
	if s := statut(t, c, srv.URL+"/api/moi"); s != http.StatusUnauthorized {
		t.Fatalf("/api/moi après échec : %d", s)
	}
}

func TestBlocageApresEchecs(t *testing.T) {
	srv, _ := preparer(t)
	c := client(t)
	for i := 0; i < auth.EchecsMax-1; i++ {
		connecter(t, c, srv.URL, "demo", "caissier", "mauvais123")
	}
	if rep := connecter(t, c, srv.URL, "demo", "caissier", "mauvais123"); rep.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("statut %d, attendu 429", rep.StatusCode)
	}
	// Même le bon mot de passe est refusé pendant le blocage.
	if rep := connecter(t, c, srv.URL, "demo", "caissier", demo.MotDePasse); rep.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("bon mot de passe pendant le blocage : statut %d", rep.StatusCode)
	}
}

// Chaque rôle n'ouvre que les modules prévus pour lui, et rien d'autre.
func TestDroitsParRole(t *testing.T) {
	srv, _ := preparer(t)
	for _, compte := range demo.Comptes {
		c := client(t)
		if rep := connecter(t, c, srv.URL, "demo", compte.Identifiant, demo.MotDePasse); rep.StatusCode != http.StatusOK {
			t.Fatalf("connexion %s : %d", compte.Identifiant, rep.StatusCode)
		}
		for _, m := range roles.Modules {
			attendu := http.StatusForbidden
			if m.Peut(compte.Role) {
				attendu = http.StatusOK
			}
			if s := statut(t, c, srv.URL+"/api/modules/"+m.ID); s != attendu {
				t.Errorf("%s → %s : statut %d, attendu %d", compte.Identifiant, m.ID, s, attendu)
			}
		}
	}
}

func TestCaissierNePeutPasOuvrirLesConsultations(t *testing.T) {
	srv, reg := preparer(t)
	c := client(t)
	connecter(t, c, srv.URL, "demo", "caissier", demo.MotDePasse)
	if s := statut(t, c, srv.URL+"/api/modules/consultations"); s != http.StatusForbidden {
		t.Fatalf("statut %d, attendu 403", s)
	}
	if s := statut(t, c, srv.URL+"/api/journal"); s != http.StatusForbidden {
		t.Fatalf("journal : statut %d, attendu 403", s)
	}
	// Le refus est inscrit au journal.
	cl, _ := reg.Ouvrir("demo")
	entrees, _ := audit.Derniers(cl.DB, 10)
	trouve := false
	for _, e := range entrees {
		if e.Identifiant == "caissier" && e.Action == audit.AccesRefuse && e.Cible == "consultations" {
			trouve = true
		}
	}
	if !trouve {
		t.Fatal("le refus d'accès n'est pas dans le journal d'audit")
	}
}

func TestDirecteurLitLeJournal(t *testing.T) {
	srv, _ := preparer(t)
	c := client(t)
	connecter(t, c, srv.URL, "demo", "directeur", demo.MotDePasse)
	rep, err := c.Get(srv.URL + "/api/journal")
	if err != nil {
		t.Fatal(err)
	}
	defer rep.Body.Close()
	var entrees []audit.Entree
	json.NewDecoder(rep.Body).Decode(&entrees)
	if len(entrees) == 0 || entrees[0].Action != audit.Connexion || entrees[0].Identifiant != "directeur" {
		t.Fatalf("journal inattendu : %+v", entrees)
	}
}

func TestDeconnexion(t *testing.T) {
	srv, _ := preparer(t)
	c := client(t)
	connecter(t, c, srv.URL, "demo", "medecin", demo.MotDePasse)
	rep, err := c.Post(srv.URL+"/api/deconnexion", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	rep.Body.Close()
	if s := statut(t, c, srv.URL+"/api/moi"); s != http.StatusUnauthorized {
		t.Fatalf("après déconnexion : %d", s)
	}
}

// Une session d'une clinique ne donne aucun accès à une autre clinique,
// même avec un compte du même nom.
func TestIsolationEntreCliniques(t *testing.T) {
	srv, reg := preparer(t)
	autre, err := reg.Creer("autre", "Autre clinique")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := auth.CreerUtilisateur(autre.DB, "medecin", "Dr Autre", roles.Medecin, "autre2026"); err != nil {
		t.Fatal(err)
	}
	// Le mot de passe de la clinique démo ne marche pas dans l'autre.
	if rep := connecter(t, client(t), srv.URL, "autre", "medecin", demo.MotDePasse); rep.StatusCode != http.StatusUnauthorized {
		t.Fatalf("statut %d, attendu 401", rep.StatusCode)
	}
	// Un jeton de la clinique démo présenté avec le code de l'autre clinique est refusé.
	rep := connecter(t, client(t), srv.URL, "demo", "medecin", demo.MotDePasse)
	var valeur string
	for _, ck := range rep.Cookies() {
		if ck.Name == NomCookie {
			valeur = ck.Value
		}
	}
	_, jeton, _ := strings.Cut(valeur, ".")
	req, _ := http.NewRequest("GET", srv.URL+"/api/moi", nil)
	req.AddCookie(&http.Cookie{Name: NomCookie, Value: "autre." + jeton})
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("jeton d'une autre clinique accepté : %d", r.StatusCode)
	}
}

func TestCodeCliniqueDangereux(t *testing.T) {
	srv, _ := preparer(t)
	if rep := connecter(t, client(t), srv.URL, "../demo", "medecin", demo.MotDePasse); rep.StatusCode != http.StatusUnauthorized {
		t.Fatalf("statut %d, attendu 401", rep.StatusCode)
	}
}

func TestConnexionExigeJSON(t *testing.T) {
	srv, _ := preparer(t)
	rep, err := http.Post(srv.URL+"/api/connexion", "application/x-www-form-urlencoded",
		strings.NewReader("clinique=demo&identifiant=medecin&motDePasse="+demo.MotDePasse))
	if err != nil {
		t.Fatal(err)
	}
	rep.Body.Close()
	if rep.StatusCode != http.StatusUnsupportedMediaType {
		t.Fatalf("statut %d, attendu 415", rep.StatusCode)
	}
}

func TestJournalInalterable(t *testing.T) {
	_, reg := preparer(t)
	c, _ := reg.Ouvrir("demo")
	if _, err := c.DB.Exec(`DELETE FROM journal_audit`); err == nil {
		t.Fatal("le journal d'audit a pu être effacé")
	}
	if _, err := c.DB.Exec(`UPDATE journal_audit SET action = 'x'`); err == nil {
		t.Fatal("le journal d'audit a pu être modifié")
	}
}
