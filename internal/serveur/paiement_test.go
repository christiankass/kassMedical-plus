package serveur

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/christiankass/kassmedical-plus/internal/demo"
	"github.com/christiankass/kassmedical-plus/internal/paiement"
)

// fauxPawaPay répond comme l'essai gratuit de pawaPay : tout dépôt est
// payé dès qu'on demande son état.
func fauxPawaPay(t *testing.T, jeton string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
					"currencies": []any{map[string]any{"currency": "CDF"}}}}}}}
		case r.URL.Path == "/v2/predict-provider":
			rep = map[string]any{"country": "COD", "provider": "VODACOM_MPESA_COD", "phoneNumber": corps["phoneNumber"]}
		case r.URL.Path == "/v2/deposits":
			rep = map[string]any{"depositId": corps["depositId"], "status": "ACCEPTED"}
		case strings.HasPrefix(r.URL.Path, "/v2/deposits/"):
			rep = map[string]any{"status": "FOUND", "data": map[string]any{"status": "COMPLETED", "providerTransactionId": "MP1"}}
		}
		_ = json.NewEncoder(w).Encode(rep)
	}))
	t.Cleanup(srv.Close)
	ancien := paiement.Adresses[paiement.ModeEssai]
	paiement.Adresses[paiement.ModeEssai] = srv.URL
	t.Cleanup(func() { paiement.Adresses[paiement.ModeEssai] = ancien })
}

func TestComptePaiementEtPaiementDEssai(t *testing.T) {
	const jeton = "jeton-du-sandbox-pawapay-0123456789-abcd"
	fauxPawaPay(t, jeton)
	srv, _ := preparer(t)
	dir := client(t)
	connecter(t, dir, srv.URL, demo.Code, "directeur", demo.MotDePasse)
	adresse := srv.URL + "/api/parametres/paiement"

	var lu struct {
		Compte   paiement.Compte `json:"compte"`
		Monnaies []string        `json:"monnaies"`
	}
	if st := envoyerJSON(t, dir, "GET", adresse, nil, &lu); st != http.StatusOK || lu.Compte.Configure ||
		strings.Join(lu.Monnaies, ",") != "CDF,USD" {
		t.Fatalf("lecture : %d %+v", st, lu)
	}
	var e struct{ Erreur string }
	if st := envoyerJSON(t, dir, "PUT", adresse, map[string]string{"mode": "essai", "jeton": "faux-jeton-de-plus-de-vingt"}, &e); st != http.StatusBadRequest || !strings.Contains(e.Erreur, "refuse ce jeton") {
		t.Fatalf("mauvais jeton : %d %+v", st, e)
	}
	var c paiement.Compte
	if st := envoyerJSON(t, dir, "PUT", adresse, map[string]string{"mode": "essai", "jeton": jeton}, &c); st != http.StatusOK || c.Entreprise != "Clinique Démo" {
		t.Fatalf("enregistrement : %d %+v", st, c)
	}
	// Le jeton ne ressort jamais.
	rep, _ := dir.Get(adresse)
	brut, _ := io.ReadAll(rep.Body)
	rep.Body.Close()
	if strings.Contains(string(brut), jeton) {
		t.Fatal("le jeton ne doit jamais être renvoyé")
	}

	var p paiement.Paiement
	if st := envoyerJSON(t, dir, "POST", adresse+"/essai", map[string]any{"telephone": "0812345678", "montant": 100, "monnaie": "CDF"}, &p); st != http.StatusOK || p.Statut != paiement.StatutEnAttente {
		t.Fatalf("paiement d'essai : %d %+v", st, p)
	}
	if st := envoyerJSON(t, dir, "GET", adresse+"/essai/"+itoa(p.ID), nil, &p); st != http.StatusOK || p.Statut != paiement.StatutPaye {
		t.Fatalf("suivi : %d %+v", st, p)
	}

	// Réservé au directeur.
	caissier := client(t)
	connecter(t, caissier, srv.URL, demo.Code, "caissier", demo.MotDePasse)
	if st := statut(t, caissier, adresse); st != http.StatusForbidden {
		t.Errorf("caissier : %d", st)
	}

	if st := envoyerJSON(t, dir, "DELETE", adresse, nil, nil); st != http.StatusNoContent {
		t.Fatalf("retrait : %d", st)
	}
}
