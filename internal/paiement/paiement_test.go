package paiement

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/clinique"
	"github.com/christiankass/kassmedical-plus/internal/parametres"
)

const jetonEssai = "eyJraWQiOiIxIiwiYWxnIjoiRVMyNTYifQ.essai-du-sandbox"

// FauxPawaPay imite l'API v2 de pawaPay pour les essais.
type FauxPawaPay struct {
	mu      sync.Mutex
	Depots  map[string]map[string]any
	Final   string // statut que prend un dépôt au premier suivi : COMPLETED, FAILED ou ""
	Demande int
}

func NouveauFaux(t *testing.T) *FauxPawaPay {
	f := &FauxPawaPay{Depots: map[string]map[string]any{}, Final: "COMPLETED"}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	ancien := Adresses[ModeEssai]
	Adresses[ModeEssai] = srv.URL
	t.Cleanup(func() { Adresses[ModeEssai] = ancien })
	return f
}

func (f *FauxPawaPay) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer "+jetonEssai {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	envoyer := func(v any) { _ = json.NewEncoder(w).Encode(v) }
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/v2/active-conf":
		envoyer(map[string]any{
			"companyName": "Clinique Essai SARL",
			"countries": []any{map[string]any{
				"country": r.URL.Query().Get("country"),
				"providers": []any{
					map[string]any{"provider": "VODACOM_MPESA_COD", "displayName": "Vodacom M-Pesa",
						"currencies": []any{map[string]any{"currency": "CDF"}, map[string]any{"currency": "USD"}}},
					map[string]any{"provider": "AIRTEL_COD", "displayName": "Airtel Money",
						"currencies": map[string]any{"CDF": map[string]any{}}},
				},
			}},
		})
	case r.Method == http.MethodPost && r.URL.Path == "/v2/predict-provider":
		var req struct{ PhoneNumber string }
		_ = json.NewDecoder(r.Body).Decode(&req)
		if !strings.HasPrefix(req.PhoneNumber, "2438") {
			w.WriteHeader(http.StatusBadRequest)
			envoyer(map[string]any{"failureReason": map[string]string{"failureCode": "INVALID_PHONE_NUMBER"}})
			return
		}
		envoyer(map[string]string{"country": "COD", "provider": "VODACOM_MPESA_COD", "phoneNumber": req.PhoneNumber})
	case r.Method == http.MethodPost && r.URL.Path == "/v2/deposits":
		var d map[string]any
		_ = json.NewDecoder(r.Body).Decode(&d)
		f.Demande++
		id, _ := d["depositId"].(string)
		if _, deja := f.Depots[id]; deja {
			envoyer(map[string]string{"depositId": id, "status": "DUPLICATE_IGNORED"})
			return
		}
		if d["amount"] == "13" {
			envoyer(map[string]any{"depositId": id, "status": "REJECTED",
				"failureReason": map[string]string{"failureCode": "AMOUNT_TOO_SMALL", "failureMessage": "Montant trop petit"}})
			return
		}
		d["status"] = "ACCEPTED"
		f.Depots[id] = d
		envoyer(map[string]string{"depositId": id, "status": "ACCEPTED"})
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v2/deposits/"):
		id := strings.TrimPrefix(r.URL.Path, "/v2/deposits/")
		d, ok := f.Depots[id]
		if !ok {
			envoyer(map[string]string{"status": "NOT_FOUND"})
			return
		}
		if f.Final != "" {
			d["status"] = f.Final
		}
		data := map[string]any{"depositId": id, "status": d["status"], "providerTransactionId": "MP261030.1234"}
		if d["status"] == "FAILED" {
			data["failureReason"] = map[string]string{"failureCode": "PAYER_LIMIT_REACHED", "failureMessage": "Le patient a refusé"}
		}
		envoyer(map[string]any{"status": "FOUND", "data": data})
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func nouvelleClinique(t *testing.T) *sql.DB {
	t.Helper()
	reg, err := clinique.NouveauRegistre(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(reg.Fermer)
	c, err := reg.Creer("test", "Clinique Sainte-Grâce")
	if err != nil {
		t.Fatal(err)
	}
	if err := parametres.DefinirPays(c.DB, "CD"); err != nil {
		t.Fatal(err)
	}
	return c.DB
}

func saisie(t *testing.T, err error) {
	t.Helper()
	var e ErreurSaisie
	if !errors.As(err, &e) {
		t.Fatalf("attendu une erreur de saisie, obtenu %v", err)
	}
}

func TestTelephone(t *testing.T) {
	for numero, attendu := range map[string]string{
		"0812345678":        "243812345678",
		"081 234 56 78":     "243812345678",
		"812345678":         "243812345678",
		"+243 81 234 5678":  "243812345678",
		"00243812345678":    "243812345678",
		"243812345678":      "243812345678",
		"+242 06 123 45 67": "242061234567",
	} {
		n, err := Telephone(numero, "+243")
		if err != nil || n != attendu {
			t.Errorf("Telephone(%q) = %q, %v ; attendu %q", numero, n, err, attendu)
		}
	}
	if _, err := Telephone("0812", "+243"); err == nil {
		t.Error("un numéro incomplet devrait être refusé")
	}
}

func TestEnregistrerCompte(t *testing.T) {
	NouveauFaux(t)
	db := nouvelleClinique(t)
	ctx := context.Background()

	c, err := LireCompte(db)
	if err != nil || c.Configure {
		t.Fatalf("pas de compte au départ : %+v, %v", c, err)
	}
	_, err = Enregistrer(ctx, db, ModeEssai, "mauvais-jeton-de-vingt-caracteres", "directeur")
	saisie(t, err)
	_, err = Enregistrer(ctx, db, ModeEssai, "", "directeur")
	saisie(t, err)

	c, err = Enregistrer(ctx, db, ModeEssai, "  "+jetonEssai+"\n", "directeur")
	if err != nil {
		t.Fatal(err)
	}
	if !c.Configure || c.Entreprise != "Clinique Essai SARL" || c.JetonFin != "dbox" || len(c.Operateurs) != 2 {
		t.Fatalf("compte : %+v", c)
	}
	if o := c.Operateurs[0]; o.Nom != "Vodacom M-Pesa" || strings.Join(o.Monnaies, ",") != "CDF,USD" {
		t.Errorf("opérateur : %+v", o)
	}
	if o := c.Operateurs[1]; strings.Join(o.Monnaies, ",") != "CDF" {
		t.Errorf("monnaies données en objet : %+v", o)
	}
	// Revérifier sans recoller le jeton.
	if _, err := Enregistrer(ctx, db, ModeEssai, "", "directeur"); err != nil {
		t.Fatal(err)
	}
	// Changer de mode demande le jeton du nouveau mode.
	_, err = Enregistrer(ctx, db, ModeReel, "", "directeur")
	saisie(t, err)

	if err := Retirer(db); err != nil {
		t.Fatal(err)
	}
	if c, _ := LireCompte(db); c.Configure {
		t.Error("le compte devrait être retiré")
	}
}

func TestPaiementDEssai(t *testing.T) {
	faux := NouveauFaux(t)
	db := nouvelleClinique(t)
	ctx := context.Background()

	_, err := Essayer(ctx, db, "0812345678", 100, "CDF", "directeur")
	saisie(t, err) // pas encore de compte

	if _, err := Enregistrer(ctx, db, ModeEssai, jetonEssai, "directeur"); err != nil {
		t.Fatal(err)
	}
	_, err = Essayer(ctx, db, "0812345678", 100, "XOF", "directeur")
	saisie(t, err)
	_, err = Essayer(ctx, db, "0712345678", 100, "CDF", "directeur")
	saisie(t, err) // numéro non reconnu

	p, err := Essayer(ctx, db, "081 234 56 78", 100, "CDF", "directeur")
	if err != nil {
		t.Fatal(err)
	}
	if p.Statut != StatutEnAttente || p.Telephone != "243812345678" || p.NomOperateur != "Vodacom M-Pesa" || p.Mode != ModeEssai {
		t.Fatalf("paiement : %+v", p)
	}
	d := faux.Depots[p.Reference]
	if d["amount"] != "100" || d["currency"] != "CDF" || d["customerMessage"] != "Clinique Sainte Grace" {
		t.Errorf("demande envoyée : %v", d)
	}

	p, err = Actualiser(ctx, db, p.ID)
	if err != nil || p.Statut != StatutPaye || p.RefOperateur != "MP261030.1234" || p.TermineLe == "" {
		t.Fatalf("après suivi : %+v, %v", p, err)
	}
	// Un paiement terminé ne se redemande plus.
	n := faux.Demande
	if p, _ = Actualiser(ctx, db, p.ID); p.Statut != StatutPaye || faux.Demande != n {
		t.Error("un paiement terminé ne doit plus changer")
	}

	// Refus net du prestataire : rien n'est demandé au patient.
	if p, err := Essayer(ctx, db, "0812345678", 13, "CDF", "directeur"); err != nil || p.Statut != StatutEchoue || p.Motif != "Montant trop petit" {
		t.Errorf("refus du prestataire : %+v, %v", p, err)
	}

	// Refus du patient.
	faux.Final = "FAILED"
	p, _ = Essayer(ctx, db, "0812345678", 100, "USD", "directeur")
	p, _ = Actualiser(ctx, db, p.ID)
	if p.Statut != StatutEchoue || p.Motif != "Le patient a refusé" {
		t.Errorf("refus : %+v", p)
	}

	// Pas de réponse après 5 minutes : à vérifier, jamais payé.
	faux.Final = ""
	p, _ = Essayer(ctx, db, "0812345678", 100, "CDF", "directeur")
	if p, _ = Actualiser(ctx, db, p.ID); p.Statut != StatutEnAttente {
		t.Errorf("trop tôt pour « à vérifier » : %+v", p)
	}
	vieux := time.Now().Add(-6 * time.Minute).UTC().Format(time.RFC3339)
	if _, err := db.Exec(`UPDATE paiements_mobiles SET cree_le = ? WHERE id = ?`, vieux, p.ID); err != nil {
		t.Fatal(err)
	}
	if p, _ = Actualiser(ctx, db, p.ID); p.Statut != StatutAVerifier {
		t.Errorf("après 5 minutes : %+v", p)
	}
	// Une confirmation tardive est encore prise.
	faux.Final = "COMPLETED"
	if p, _ = Actualiser(ctx, db, p.ID); p.Statut != StatutPaye {
		t.Errorf("confirmation tardive : %+v", p)
	}

	l, err := Essais(db, 10)
	if err != nil || len(l) != 4 || l[0].ID != p.ID {
		t.Fatalf("essais : %d, %v", len(l), err)
	}
}

func TestMessageClient(t *testing.T) {
	for entree, attendu := range map[string]string{
		"Clinique Sainte-Grâce": "Clinique Sainte Grace",
		"CMC":                   "",
		"Centre Médical Ngaliema de Kinshasa (RD)": "Centre Medical",
		"Polyclinique-de-l'Universite-Kinshasa":    "Polyclinique de l",
	} {
		if m := messageClient(entree); m != attendu {
			t.Errorf("messageClient(%q) = %q ; attendu %q", entree, m, attendu)
		}
	}
}
