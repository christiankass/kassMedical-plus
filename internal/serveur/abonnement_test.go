package serveur

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/plateforme"
	"github.com/christiankass/kassmedical-plus/internal/synchro"
)

type etatAbonnementTest struct {
	Prix       int64  `json:"prix"`
	Devise     string `json:"devise"`
	PayeJusqua string `json:"payeJusqua"`
	Paiement   bool   `json:"paiement"`
	Groupe     bool   `json:"groupe"`
}

type suiviAbonnementTest struct {
	Paiement struct {
		Reference string `json:"reference"`
		Statut    string `json:"statut"`
		Montant   int64  `json:"montant"`
		Monnaie   string `json:"monnaie"`
	} `json:"paiement"`
	Abonnement etatAbonnementTest `json:"abonnement"`
}

func TestAbonnementPayeEnLigne(t *testing.T) {
	const jeton = "jeton-kassmedical-pawapay-0123456789-wxyz"
	faux := nouveauPawaPayReglable(t, jeton)
	local, srvLocal, adminLocal := serveurDeTest(t, false)
	enLigne, srvEnLigne, adminEnLigne := serveurDeTest(t, true)
	creerCliniqueTest(t, srvLocal, adminLocal)
	var ab map[string]string
	envoyerJSON(t, adminEnLigne, "POST", srvEnLigne.URL+"/api/admin/abonnements",
		map[string]string{"code": "sg2026", "nom": "Clinique Sainte-Grâce"}, &ab)
	dir := nouveauClient()
	connecter(t, dir, srvLocal.URL, "sg2026", "directeur", "direction2026")
	ctx := context.Background()

	// Pas encore reliée.
	var lu struct {
		Liee       bool                `json:"liee"`
		Abonnement *etatAbonnementTest `json:"abonnement"`
	}
	envoyerJSON(t, dir, "GET", srvLocal.URL+"/api/abonnement", nil, &lu)
	if lu.Liee || lu.Abonnement != nil {
		t.Fatalf("avant liaison : %+v", lu)
	}
	if st := envoyerJSON(t, dir, "POST", srvLocal.URL+"/api/abonnement/paiement", map[string]any{"mois": 1, "telephone": "0812345678"}, nil); st != http.StatusBadRequest {
		t.Fatalf("payer sans liaison : %d", st)
	}
	envoyerJSON(t, adminLocal, "PUT", srvLocal.URL+"/api/admin/cliniques/sg2026/liaison",
		map[string]string{"adresse": srvEnLigne.URL, "cle": ab["cle"]}, nil)
	local.Synchroniser(ctx)
	envoyerJSON(t, dir, "GET", srvLocal.URL+"/api/abonnement", nil, &lu)
	if !lu.Liee || lu.Abonnement == nil || lu.Abonnement.Paiement {
		t.Fatalf("après liaison, sans prix : %+v", lu)
	}

	// Le compte de kassMedical+ et le prix, réglés dans l'espace admin.
	if st := envoyerJSON(t, adminLocal, "PUT", srvLocal.URL+"/api/admin/paiement",
		map[string]string{"mode": "essai", "jeton": jeton, "pays": "CD"}, nil); st != http.StatusBadRequest {
		t.Fatalf("compte sur le serveur d'une clinique : %d", st)
	}
	if st := envoyerJSON(t, adminEnLigne, "PUT", srvEnLigne.URL+"/api/admin/paiement",
		map[string]string{"mode": "essai", "jeton": jeton, "pays": "CD"}, nil); st != http.StatusOK {
		t.Fatalf("compte de kassMedical+ : %d", st)
	}
	if st := envoyerJSON(t, adminEnLigne, "PUT", srvEnLigne.URL+"/api/admin/abonnements/sg2026/tarif",
		map[string]any{"prix": 50, "devise": "XAF"}, nil); st != http.StatusOK {
		t.Fatalf("tarif : %d", st)
	}
	local.Synchroniser(ctx)
	// Le franc CFA ne passe pas par le Mobile Money de la RDC.
	if st := envoyerJSON(t, dir, "POST", srvLocal.URL+"/api/abonnement/paiement", map[string]any{"mois": 1, "telephone": "0812345678"}, nil); st != http.StatusBadRequest {
		t.Fatalf("mauvaise monnaie : %d", st)
	}
	envoyerJSON(t, adminEnLigne, "PUT", srvEnLigne.URL+"/api/admin/abonnements/sg2026/tarif", map[string]any{"prix": 50, "devise": "USD"}, nil)
	local.Synchroniser(ctx)
	envoyerJSON(t, dir, "GET", srvLocal.URL+"/api/abonnement", nil, &lu)
	if !lu.Abonnement.Paiement || lu.Abonnement.Prix != 50 {
		t.Fatalf("paiement ouvert : %+v", lu.Abonnement)
	}
	if st := envoyerJSON(t, dir, "POST", srvLocal.URL+"/api/abonnement/paiement", map[string]any{"mois": 2, "telephone": "0812345678"}, nil); st != http.StatusBadRequest {
		t.Fatalf("2 mois : %d", st)
	}

	var s suiviAbonnementTest
	if st := envoyerJSON(t, dir, "POST", srvLocal.URL+"/api/abonnement/paiement", map[string]any{"mois": 3, "telephone": "0812345678"}, &s); st != http.StatusCreated ||
		s.Paiement.Statut != "en_attente" || s.Paiement.Montant != 150 || s.Paiement.Monnaie != "USD" {
		t.Fatalf("demande : %d %+v", st, s)
	}
	if len(faux.recus) != 1 || faux.recus[0]["amount"] != "150" || faux.recus[0]["currency"] != "USD" {
		t.Fatalf("envoyé à pawaPay : %v", faux.recus)
	}
	if st := envoyerJSON(t, dir, "POST", srvLocal.URL+"/api/abonnement/paiement", map[string]any{"mois": 1, "telephone": "0812345678"}, nil); st != http.StatusBadRequest {
		t.Fatalf("deuxième demande : %d", st)
	}

	// Une autre clinique ne voit pas ce paiement, même avec sa clé.
	corps, _ := json.Marshal(map[string]string{"clinique": "autre", "reference": s.Paiement.Reference})
	req, _ := http.NewRequest("POST", srvEnLigne.URL+"/api/synchro/abonnement/suivi", bytes.NewReader(corps))
	cle, _ := synchro.SeparerCle(ab["cle"])
	req.Header.Set("Authorization", "Bearer "+cle)
	req.Header.Set("Content-Type", "application/json")
	if rep, err := http.DefaultClient.Do(req); err != nil || rep.StatusCode != http.StatusForbidden {
		t.Fatalf("autre clinique : %v %v", err, rep)
	}

	// Le directeur valide : la date de fin est repoussée de 3 mois, une
	// seule fois, et la clinique la connaît tout de suite.
	faux.changer("COMPLETED")
	envoyerJSON(t, dir, "GET", srvLocal.URL+"/api/abonnement/paiement/"+s.Paiement.Reference, nil, &s)
	veut := plateforme.Prolonger("", 3, time.Now())
	if s.Paiement.Statut != "paye" || s.Abonnement.PayeJusqua != veut {
		t.Fatalf("après validation : %+v (veut %s)", s, veut)
	}
	if err := enLigne.Plateforme.SuivreTout(ctx); err != nil {
		t.Fatal(err)
	}
	envoyerJSON(t, dir, "GET", srvLocal.URL+"/api/abonnement/paiement/"+s.Paiement.Reference, nil, &s)
	envoyerJSON(t, dir, "GET", srvLocal.URL+"/api/abonnement", nil, &lu)
	if s.Abonnement.PayeJusqua != veut || lu.Abonnement.PayeJusqua != veut {
		t.Fatalf("compté deux fois : %+v %+v", s.Abonnement, lu.Abonnement)
	}

	// L'espace admin voit le paiement, jamais le jeton.
	brut := lireBrut(t, adminEnLigne, srvEnLigne.URL+"/api/admin/paiement")
	if strings.Contains(brut, jeton) || !strings.Contains(brut, s.Paiement.Reference) || !strings.Contains(brut, `"crediteLe":"20`) {
		t.Fatalf("admin : %s", brut)
	}

	// Dans un groupe, la clinique ne paie plus seule.
	var g struct {
		ID int64 `json:"id"`
	}
	envoyerJSON(t, adminEnLigne, "POST", srvEnLigne.URL+"/api/admin/groupes", map[string]any{"nom": "Sainte-Grâce", "prix": 80, "devise": "USD"}, &g)
	envoyerJSON(t, adminEnLigne, "PUT", srvEnLigne.URL+"/api/admin/abonnements/sg2026/groupe", map[string]any{"groupe": g.ID}, nil)
	local.Synchroniser(ctx)
	envoyerJSON(t, dir, "GET", srvLocal.URL+"/api/abonnement", nil, &lu)
	if !lu.Abonnement.Groupe || lu.Abonnement.Paiement {
		t.Fatalf("dans un groupe : %+v", lu.Abonnement)
	}
	if st := envoyerJSON(t, dir, "POST", srvLocal.URL+"/api/abonnement/paiement", map[string]any{"mois": 1, "telephone": "0812345678"}, nil); st != http.StatusBadRequest {
		t.Fatalf("paiement dans un groupe : %d", st)
	}
}

func lireBrut(t *testing.T, c *http.Client, url string) string {
	t.Helper()
	rep, err := c.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer rep.Body.Close()
	var b bytes.Buffer
	b.ReadFrom(rep.Body)
	return b.String()
}
