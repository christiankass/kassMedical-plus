package serveur

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/caisse"
	"github.com/christiankass/kassmedical-plus/internal/demo"
	"github.com/christiankass/kassmedical-plus/internal/synchro"
)

type suiviTest struct {
	Reference string `json:"reference"`
	Statut    string `json:"statut"`
	Motif     string `json:"motif"`
	Montant   int64  `json:"montant"`
	Monnaie   string `json:"monnaie"`
	Telephone string `json:"telephone"`
	Operateur string `json:"operateur"`
}

type moiPatientTest struct {
	Paiement struct {
		Possible bool     `json:"possible"`
		Monnaies []string `json:"monnaies"`
	} `json:"paiement"`
}

// factureDuPatient est une facture créée pour un patient, avec l'acte
// facturé.
type factureDuPatient struct {
	factureTest
	Patient struct {
		ID int64 `json:"id"`
	} `json:"patient"`
	acte int64
}

type facturePatientTest struct {
	Facture factureTest `json:"facture"`
	EnCours *suiviTest  `json:"enCours"`
}

// patientAvecFacture crée un patient, son code d'accès et une facture de
// 25 000 FC ; il renvoie le numéro du patient, son code et la facture.
// L'accueil crée le patient ; le directeur, l'acte et la facture.
func patientAvecFacture(t *testing.T, acc, c *http.Client, url string) (string, string, factureDuPatient) {
	t.Helper()
	id := creerJosephine(t, acc, url)
	var fiche struct {
		Code    string `json:"code"`
		Patient struct {
			Numero string `json:"numero"`
		} `json:"patient"`
	}
	if st := envoyerJSON(t, acc, "POST", fmt.Sprintf("%s/api/patients/%d/acces", url, int64(id)), nil, &fiche); st != http.StatusCreated {
		t.Fatalf("code d'accès : %d", st)
	}
	var acte struct {
		ID int64 `json:"id"`
	}
	envoyerJSON(t, c, "POST", url+"/api/parametres/actes", map[string]any{"code": "pans", "nom": "Pansement simple", "prix": 25000, "actif": true}, &acte)
	var f factureDuPatient
	if st := envoyerJSON(t, c, "POST", url+"/api/caisse/factures", map[string]any{"patientId": int64(id),
		"ajouts": []map[string]any{{"type": "acte", "id": acte.ID, "quantite": 1}}}, &f); st != http.StatusCreated {
		t.Fatalf("facture : %d", st)
	}
	f.acte = acte.ID
	return fiche.Patient.Numero, fiche.Code, f
}

func TestPaiementDepuisLEspacePatient(t *testing.T) {
	const jeton = "jeton-du-sandbox-pawapay-0123456789-abcd"
	faux := nouveauPawaPayReglable(t, jeton)
	srv, reg := preparer(t)
	dir := connecte(t, srv.URL, "directeur")
	numero, code, f := patientAvecFacture(t, connecte(t, srv.URL, "accueil"), dir, srv.URL)

	pat := nouveauClient()
	if st := connecterPatient(t, pat, srv.URL, demo.Code, numero, code); st != http.StatusOK {
		t.Fatalf("connexion du patient : %d", st)
	}
	payer := srv.URL + "/api/patient/factures/" + itoa(f.ID) + "/mobile"
	demande := map[string]any{"telephone": "0812345678", "montant": 25000, "monnaie": "CDF"}

	// Pas encore ouvert par la clinique.
	var moi moiPatientTest
	envoyerJSON(t, pat, "GET", srv.URL+"/api/patient/moi", nil, &moi)
	if moi.Paiement.Possible {
		t.Fatal("paiement proposé sans réglage")
	}
	if st := envoyerJSON(t, pat, "POST", payer, demande, nil); st != http.StatusBadRequest {
		t.Fatalf("paiement fermé : %d", st)
	}
	if st := envoyerJSON(t, dir, "PUT", srv.URL+"/api/parametres/paiement/espace-patient", map[string]bool{"actif": true}, nil); st != http.StatusBadRequest {
		t.Fatalf("ouvert sans compte : %d", st)
	}
	envoyerJSON(t, dir, "PUT", srv.URL+"/api/parametres/paiement", map[string]string{"mode": "essai", "jeton": jeton}, nil)
	if st := envoyerJSON(t, dir, "PUT", srv.URL+"/api/parametres/paiement/espace-patient", map[string]bool{"actif": true}, nil); st != http.StatusOK {
		t.Fatalf("ouverture : %d", st)
	}
	envoyerJSON(t, pat, "GET", srv.URL+"/api/patient/moi", nil, &moi)
	if !moi.Paiement.Possible || strings.Join(moi.Paiement.Monnaies, ",") != "CDF" {
		t.Fatalf("paiement ouvert : %+v", moi.Paiement)
	}

	// Une facture d'un autre patient est introuvable.
	cai := connecte(t, srv.URL, "caissier")
	var autre factureTest
	envoyerJSON(t, cai, "POST", srv.URL+"/api/caisse/factures", map[string]any{"client": "Mme Kabeya",
		"ajouts": []map[string]any{{"type": "acte", "id": f.acte, "quantite": 1}}}, &autre)
	if st := envoyerJSON(t, pat, "POST", srv.URL+"/api/patient/factures/"+itoa(autre.ID)+"/mobile", demande, nil); autre.ID == 0 || st != http.StatusNotFound {
		t.Fatalf("facture d'un autre : %d %+v", st, autre)
	}

	var s suiviTest
	if st := envoyerJSON(t, pat, "POST", payer, demande, &s); st != http.StatusCreated || s.Statut != "en_attente" || s.Operateur != "Vodacom M-Pesa" {
		t.Fatalf("demande : %d %+v", st, s)
	}
	if st := envoyerJSON(t, pat, "POST", payer, demande, nil); st != http.StatusBadRequest {
		t.Fatalf("deuxième demande : %d", st)
	}
	var fp facturePatientTest
	envoyerJSON(t, pat, "GET", srv.URL+"/api/patient/factures/"+itoa(f.ID), nil, &fp)
	if fp.EnCours == nil || fp.EnCours.Reference != s.Reference {
		t.Fatalf("demande en cours à la réouverture : %+v", fp)
	}

	faux.changer("COMPLETED")
	envoyerJSON(t, pat, "GET", srv.URL+"/api/patient/mobile/"+s.Reference, nil, &s)
	if s.Statut != "paye" {
		t.Fatalf("après validation : %+v", s)
	}
	envoyerJSON(t, pat, "GET", srv.URL+"/api/patient/factures/"+itoa(f.ID), nil, &fp)
	if fp.Facture.Statut != "payee" || fp.EnCours != nil {
		t.Fatalf("facture après paiement : %+v", fp)
	}
	// Le reçu n'a pas de caissier : il n'entre dans aucune clôture.
	c, _ := reg.Ouvrir(demo.Code)
	var par string
	var sansCaissier bool
	c.DB.QueryRow(`SELECT par, caissier_id IS NULL FROM paiements WHERE facture_id = ?`, f.ID).Scan(&par, &sansCaissier)
	if !sansCaissier || !strings.HasPrefix(par, caisse.AuteurEspace) {
		t.Fatalf("reçu : par %q, sans caissier %v", par, sansCaissier)
	}
	var cloture struct {
		Caisse struct {
			Totaux struct {
				Mobile int64 `json:"mobile"`
			} `json:"totaux"`
		} `json:"caisse"`
	}
	envoyerJSON(t, cai, "GET", srv.URL+"/api/caisse/cloture", nil, &cloture)
	if cloture.Caisse.Totaux.Mobile != 0 {
		t.Fatalf("clôture du caissier : %+v", cloture)
	}
	if st := envoyerJSON(t, pat, "POST", payer, demande, nil); st != http.StatusBadRequest {
		t.Fatalf("facture payée : %d", st)
	}

	// Le compte retiré ferme le paiement depuis l'espace patient.
	envoyerJSON(t, dir, "DELETE", srv.URL+"/api/parametres/paiement", nil, nil)
	envoyerJSON(t, pat, "GET", srv.URL+"/api/patient/moi", nil, &moi)
	if moi.Paiement.Possible {
		t.Fatal("paiement encore proposé sans compte")
	}
}

func TestPaiementDepuisLEspacePatientEnLigne(t *testing.T) {
	const jeton = "jeton-du-sandbox-pawapay-0123456789-abcd"
	faux := nouveauPawaPayReglable(t, jeton)
	local, srvLocal, adminLocal := serveurDeTest(t, false)
	enLigne, srvEnLigne, adminEnLigne := serveurDeTest(t, true)
	creerCliniqueTest(t, srvLocal, adminLocal)
	var ab map[string]string
	envoyerJSON(t, adminEnLigne, "POST", srvEnLigne.URL+"/api/admin/abonnements",
		map[string]string{"code": "sg2026", "nom": "Clinique Sainte-Grâce"}, &ab)
	if st := envoyerJSON(t, adminLocal, "PUT", srvLocal.URL+"/api/admin/cliniques/sg2026/liaison",
		map[string]string{"adresse": srvEnLigne.URL, "cle": ab["cle"]}, nil); st != http.StatusOK {
		t.Fatalf("liaison : %d", st)
	}
	dir := nouveauClient()
	connecter(t, dir, srvLocal.URL, "sg2026", "directeur", "direction2026")
	envoyerJSON(t, dir, "POST", srvLocal.URL+"/api/parametres/personnel", map[string]any{
		"identifiant": "accueil1", "nomComplet": "A. Mukendi", "role": "accueil", "motDePasse": "accueil2026"}, nil)
	acc := nouveauClient()
	connecter(t, acc, srvLocal.URL, "sg2026", "accueil1", "accueil2026")
	numero, code, f := patientAvecFacture(t, acc, dir, srvLocal.URL)
	envoyerJSON(t, dir, "PUT", srvLocal.URL+"/api/parametres/paiement", map[string]string{"mode": "essai", "jeton": jeton}, nil)
	envoyerJSON(t, dir, "PUT", srvLocal.URL+"/api/parametres/paiement/espace-patient", map[string]bool{"actif": true}, nil)
	ctx := context.Background()
	local.Synchroniser(ctx)

	// Le patient paie depuis chez lui, sur le serveur en ligne.
	pat := nouveauClient()
	if st := connecterPatient(t, pat, srvEnLigne.URL, "sg2026", numero, code); st != http.StatusOK {
		t.Fatalf("connexion en ligne : %d", st)
	}
	var moi moiPatientTest
	envoyerJSON(t, pat, "GET", srvEnLigne.URL+"/api/patient/moi", nil, &moi)
	if !moi.Paiement.Possible {
		t.Fatalf("paiement en ligne : %+v", moi)
	}
	payer := srvEnLigne.URL + "/api/patient/factures/" + itoa(f.ID) + "/mobile"
	if st := envoyerJSON(t, pat, "POST", payer, map[string]any{"telephone": "0812345678", "montant": 30000, "monnaie": "CDF"}, nil); st != http.StatusBadRequest {
		t.Fatalf("plus que le reste : %d", st)
	}
	var s suiviTest
	if st := envoyerJSON(t, pat, "POST", payer, map[string]any{"telephone": "081 234 56 78", "montant": 25000, "monnaie": "CDF"}, &s); st != http.StatusCreated ||
		s.Statut != synchro.DemandeNouvelle || s.Telephone != "243812345678" {
		t.Fatalf("demande en ligne : %d %+v", st, s)
	}

	// Le serveur de la clinique prend la demande, l'envoie à pawaPay avec
	// la même référence, puis redit qu'elle attend le patient.
	if err := local.relayerClinique(ctx, "sg2026"); err != nil {
		t.Fatal(err)
	}
	if len(faux.recus) != 1 || faux.recus[0]["depositId"] != s.Reference {
		t.Fatalf("envoyé à pawaPay : %v", faux.recus)
	}
	envoyerJSON(t, pat, "GET", srvEnLigne.URL+"/api/patient/mobile/"+s.Reference, nil, &s)
	if s.Statut != "en_attente" || s.Operateur != "Vodacom M-Pesa" {
		t.Fatalf("en ligne après prise : %+v", s)
	}
	// Prise une seule fois.
	if err := local.relayerClinique(ctx, "sg2026"); err != nil {
		t.Fatal(err)
	}
	if len(faux.recus) != 1 {
		t.Fatalf("demande renvoyée à pawaPay : %d", len(faux.recus))
	}

	faux.changer("COMPLETED")
	if err := local.relayerClinique(ctx, "sg2026"); err != nil {
		t.Fatal(err)
	}
	envoyerJSON(t, pat, "GET", srvEnLigne.URL+"/api/patient/mobile/"+s.Reference, nil, &s)
	if s.Statut != "paye" {
		t.Fatalf("en ligne après paiement : %+v", s)
	}
	// Le reçu arrive en ligne avec la copie suivante.
	local.Synchroniser(ctx)
	var fp facturePatientTest
	envoyerJSON(t, pat, "GET", srvEnLigne.URL+"/api/patient/factures/"+itoa(f.ID), nil, &fp)
	if fp.Facture.Statut != "payee" || fp.EnCours != nil {
		t.Fatalf("facture en ligne : %+v", fp)
	}

	// Une demande que la clinique ne prend pas à temps est abandonnée,
	// et la clinique ne l'envoie plus jamais.
	var f2 factureTest
	envoyerJSON(t, dir, "POST", srvLocal.URL+"/api/caisse/factures", map[string]any{"patientId": f.Patient.ID,
		"ajouts": []map[string]any{{"type": "acte", "id": f.acte, "quantite": 1}}}, &f2)
	local.Synchroniser(ctx)
	envoyerJSON(t, pat, "POST", srvEnLigne.URL+"/api/patient/factures/"+itoa(f2.ID)+"/mobile",
		map[string]any{"telephone": "0812345678", "montant": 25000, "monnaie": "CDF"}, &s)
	if s.Statut != synchro.DemandeNouvelle {
		t.Fatalf("deuxième demande : %+v", s)
	}
	copie, _ := enLigne.Cliniques.Copie("sg2026")
	vieux := time.Now().Add(-3 * time.Minute).UTC().Format(time.RFC3339)
	copie.DB.Exec(`UPDATE demandes_en_ligne SET cree_le = ? WHERE reference = ?`, vieux, s.Reference)
	envoyerJSON(t, pat, "GET", srvEnLigne.URL+"/api/patient/mobile/"+s.Reference, nil, &s)
	if s.Statut != synchro.DemandeRefusee || s.Motif != synchro.MotifInjoignable {
		t.Fatalf("abandonnée : %+v", s)
	}
	if err := local.relayerClinique(ctx, "sg2026"); err != nil {
		t.Fatal(err)
	}
	if len(faux.recus) != 1 {
		t.Fatalf("demande abandonnée envoyée quand même : %d", len(faux.recus))
	}
}
