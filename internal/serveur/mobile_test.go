package serveur

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/christiankass/kassmedical-plus/internal/caisse"
	"github.com/christiankass/kassmedical-plus/internal/demo"
	"github.com/christiankass/kassmedical-plus/internal/paiement"
)

// pawaPayReglable répond comme pawaPay ; l'état des dépôts suivis est
// celui qu'on lui donne (vide : toujours en cours).
type pawaPayReglable struct {
	mu    sync.Mutex
	etat  string
	recus []map[string]any
}

func (f *pawaPayReglable) changer(etat string) { f.mu.Lock(); f.etat = etat; f.mu.Unlock() }

func nouveauPawaPayReglable(t *testing.T, jeton string) *pawaPayReglable {
	f := &pawaPayReglable{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer "+jeton {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var corps map[string]any
		_ = json.NewDecoder(r.Body).Decode(&corps)
		var rep any
		switch {
		case r.URL.Path == "/v2/active-conf":
			rep = map[string]any{"companyName": "Clinique Démo", "countries": []any{map[string]any{"country": "COD",
				"providers": []any{map[string]any{"provider": "VODACOM_MPESA_COD", "displayName": "Vodacom M-Pesa",
					"currencies": []any{map[string]any{"currency": "CDF"}, map[string]any{"currency": "USD"}}}}}}}
		case r.URL.Path == "/v2/predict-provider":
			rep = map[string]any{"country": "COD", "provider": "VODACOM_MPESA_COD", "phoneNumber": corps["phoneNumber"]}
		case r.URL.Path == "/v2/deposits":
			f.recus = append(f.recus, corps)
			rep = map[string]any{"depositId": corps["depositId"], "status": "ACCEPTED"}
		case strings.HasPrefix(r.URL.Path, "/v2/deposits/"):
			etat := f.etat
			if etat == "" {
				etat = "PROCESSING"
			}
			rep = map[string]any{"status": "FOUND", "data": map[string]any{"status": etat, "providerTransactionId": "MP261030.0915",
				"failureReason": map[string]string{"failureMessage": "Solde insuffisant"}}}
		}
		_ = json.NewEncoder(w).Encode(rep)
	}))
	t.Cleanup(srv.Close)
	ancien := paiement.Adresses[paiement.ModeEssai]
	paiement.Adresses[paiement.ModeEssai] = srv.URL
	t.Cleanup(func() { paiement.Adresses[paiement.ModeEssai] = ancien })
	return f
}

type mobileTest struct {
	ID         int64  `json:"id"`
	Statut     string `json:"statut"`
	Montant    int64  `json:"montant"`
	Monnaie    string `json:"monnaie"`
	Valeur     int64  `json:"valeur"`
	PaiementID int64  `json:"paiementId"`
	Motif      string `json:"motif"`
}

func TestMobileMoneyALaCaisse(t *testing.T) {
	const jeton = "jeton-du-sandbox-pawapay-0123456789-abcd"
	faux := nouveauPawaPayReglable(t, jeton)
	srv, reg := preparer(t)
	dir := connecte(t, srv.URL, "directeur")
	cai := connecte(t, srv.URL, "caissier")

	var id struct {
		ID int64 `json:"id"`
	}
	envoyerJSON(t, dir, "POST", srv.URL+"/api/parametres/actes", map[string]any{"code": "pans", "nom": "Pansement simple", "prix": 25000, "actif": true}, &id)
	acte := id.ID
	nouvelle := func() factureTest {
		t.Helper()
		var f factureTest
		if st := envoyerJSON(t, cai, "POST", srv.URL+"/api/caisse/factures", map[string]any{"client": "Mme Kabeya",
			"ajouts": []map[string]any{{"type": "acte", "id": acte, "quantite": 1}}}, &f); st != http.StatusCreated {
			t.Fatalf("facture : %d", st)
		}
		return f
	}
	f := nouvelle()
	demande := map[string]any{"telephone": "0812345678", "montant": 25000, "monnaie": "CDF"}

	// Pas encore de compte de paiement : le Mobile Money n'est pas proposé.
	var lu struct {
		Mobile bool `json:"mobile"`
	}
	envoyerJSON(t, cai, "GET", srv.URL+"/api/caisse/factures/"+itoa(f.ID), nil, &lu)
	if lu.Mobile {
		t.Fatal("sans compte, pas de Mobile Money")
	}
	if st := envoyerJSON(t, cai, "POST", srv.URL+"/api/caisse/factures/"+itoa(f.ID)+"/mobile", demande, nil); st != http.StatusBadRequest {
		t.Fatalf("sans compte : %d", st)
	}
	if st := envoyerJSON(t, dir, "PUT", srv.URL+"/api/parametres/paiement", map[string]string{"mode": "essai", "jeton": jeton}, nil); st != http.StatusOK {
		t.Fatalf("compte : %d", st)
	}
	envoyerJSON(t, cai, "GET", srv.URL+"/api/caisse/factures/"+itoa(f.ID), nil, &lu)
	if !lu.Mobile {
		t.Fatal("avec le compte, le Mobile Money est proposé")
	}

	// Plus que le reste : refusé.
	if st := envoyerJSON(t, cai, "POST", srv.URL+"/api/caisse/factures/"+itoa(f.ID)+"/mobile",
		map[string]any{"telephone": "0812345678", "montant": 30000, "monnaie": "CDF"}, nil); st != http.StatusBadRequest {
		t.Fatalf("plus que le reste : %d", st)
	}

	var m mobileTest
	if st := envoyerJSON(t, cai, "POST", srv.URL+"/api/caisse/factures/"+itoa(f.ID)+"/mobile", demande, &m); st != http.StatusCreated || m.Statut != "en_attente" {
		t.Fatalf("demande : %d %+v", st, m)
	}
	// Une seule demande à la fois, et rien d'autre ne s'encaisse pendant ce temps.
	if st := envoyerJSON(t, cai, "POST", srv.URL+"/api/caisse/factures/"+itoa(f.ID)+"/mobile", demande, nil); st != http.StatusBadRequest {
		t.Fatalf("deuxième demande : %d", st)
	}
	if st := envoyerJSON(t, cai, "POST", srv.URL+"/api/caisse/factures/"+itoa(f.ID)+"/paiements",
		map[string]any{"mode": "especes", "recu": 25000}, nil); st != http.StatusBadRequest {
		t.Fatalf("espèces pendant la demande : %d", st)
	}
	if st := envoyerJSON(t, cai, "POST", srv.URL+"/api/caisse/factures/"+itoa(f.ID)+"/annulation", map[string]any{"motif": "erreur"}, nil); st != http.StatusBadRequest {
		t.Fatalf("annulation pendant la demande : %d", st)
	}

	var suivi struct {
		Mobile  mobileTest  `json:"mobile"`
		Facture factureTest `json:"facture"`
	}
	envoyerJSON(t, cai, "GET", srv.URL+"/api/caisse/mobile/"+itoa(m.ID), nil, &suivi)
	if suivi.Mobile.Statut != "en_attente" || suivi.Facture.Statut != "a_payer" {
		t.Fatalf("en attente : %+v", suivi)
	}

	// Le patient valide pendant que le caissier a quitté l'écran : le
	// suivi du serveur fait le reçu tout seul, une seule fois.
	faux.changer("COMPLETED")
	c, _ := reg.Ouvrir(demo.Code)
	for range 2 {
		if err := caisse.SuivreTout(context.Background(), c.DB); err != nil {
			t.Fatal(err)
		}
	}
	envoyerJSON(t, cai, "GET", srv.URL+"/api/caisse/mobile/"+itoa(m.ID), nil, &suivi)
	if suivi.Mobile.Statut != "paye" || suivi.Mobile.PaiementID == 0 || suivi.Facture.Statut != "payee" || suivi.Facture.Paye != 25000 {
		t.Fatalf("après validation : %+v", suivi)
	}
	var n int
	c.DB.QueryRow(`SELECT count(*) FROM paiements WHERE facture_id = ? AND mode = 'mobile'`, f.ID).Scan(&n)
	if n != 1 {
		t.Fatalf("%d reçus Mobile Money, attendu 1", n)
	}
	var cloture struct {
		Caisse struct {
			Totaux struct {
				Mobile  int64 `json:"mobile"`
				Especes int64 `json:"especes"`
			} `json:"totaux"`
		} `json:"caisse"`
	}
	envoyerJSON(t, cai, "GET", srv.URL+"/api/caisse/cloture", nil, &cloture)
	if cloture.Caisse.Totaux.Mobile != 25000 || cloture.Caisse.Totaux.Especes != 0 {
		t.Fatalf("caisse du caissier : %+v", cloture)
	}

	// En dollars : 9 USD au taux de 2 800 couvrent 25 000 FC.
	f2 := nouvelle()
	if st := envoyerJSON(t, cai, "PUT", srv.URL+"/api/caisse/taux", map[string]any{"taux": 2800}, nil); st >= 300 {
		t.Fatalf("taux : %d", st)
	}
	if st := envoyerJSON(t, cai, "POST", srv.URL+"/api/caisse/factures/"+itoa(f2.ID)+"/mobile",
		map[string]any{"telephone": "0812345678", "montant": 10, "monnaie": "USD"}, nil); st != http.StatusBadRequest {
		t.Fatalf("10 USD pour 25 000 FC : %d", st)
	}
	if st := envoyerJSON(t, cai, "POST", srv.URL+"/api/caisse/factures/"+itoa(f2.ID)+"/mobile",
		map[string]any{"telephone": "0812345678", "montant": 9, "monnaie": "USD"}, &m); st != http.StatusCreated || m.Valeur != 25000 {
		t.Fatalf("9 USD : %d %+v", st, m)
	}
	envoyerJSON(t, cai, "GET", srv.URL+"/api/caisse/mobile/"+itoa(m.ID), nil, &suivi)
	if suivi.Facture.Statut != "payee" {
		t.Fatalf("en dollars : %+v", suivi)
	}
	if d := faux.recus[len(faux.recus)-1]; d["amount"] != "9" || d["currency"] != "USD" {
		t.Errorf("demande envoyée : %v", d)
	}

	// Le patient refuse : la facture reste à payer.
	faux.changer("FAILED")
	f3 := nouvelle()
	envoyerJSON(t, cai, "POST", srv.URL+"/api/caisse/factures/"+itoa(f3.ID)+"/mobile", demande, &m)
	envoyerJSON(t, cai, "GET", srv.URL+"/api/caisse/mobile/"+itoa(m.ID), nil, &suivi)
	if suivi.Mobile.Statut != "echoue" || suivi.Mobile.Motif != "Solde insuffisant" || suivi.Facture.Statut != "a_payer" {
		t.Fatalf("refus : %+v", suivi)
	}
	// La facture s'encaisse alors en espèces.
	if st := envoyerJSON(t, cai, "POST", srv.URL+"/api/caisse/factures/"+itoa(f3.ID)+"/paiements",
		map[string]any{"mode": "especes", "recu": 25000}, nil); st != http.StatusCreated {
		t.Fatalf("espèces après le refus : %d", st)
	}

	// Une confirmation qui arrive après le règlement en espèces n'est pas
	// encaissée deux fois : elle est marquée à rembourser.
	faux.changer("")
	f4 := nouvelle()
	envoyerJSON(t, cai, "POST", srv.URL+"/api/caisse/factures/"+itoa(f4.ID)+"/mobile", demande, &m)
	c.DB.Exec(`UPDATE paiements_mobiles SET statut = 'a_verifier' WHERE id = ?`, m.ID)
	if st := envoyerJSON(t, cai, "POST", srv.URL+"/api/caisse/factures/"+itoa(f4.ID)+"/paiements",
		map[string]any{"mode": "especes", "recu": 25000}, nil); st != http.StatusCreated {
		t.Fatalf("espèces après « à vérifier » : %d", st)
	}
	faux.changer("COMPLETED")
	envoyerJSON(t, cai, "GET", srv.URL+"/api/caisse/mobile/"+itoa(m.ID), nil, &suivi)
	if suivi.Mobile.Statut != "paye" || suivi.Mobile.PaiementID != 0 || suivi.Mobile.Motif != caisse.ARembourser || suivi.Facture.Paye != 25000 {
		t.Fatalf("confirmation tardive : %+v", suivi)
	}
}
