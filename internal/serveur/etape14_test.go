package serveur

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

// connecterPatient ouvre l'espace d'un patient et renvoie le statut.
func connecterPatient(t *testing.T, c *http.Client, url, clinique, numero, code string) int {
	t.Helper()
	return envoyerJSON(t, c, "POST", url+"/api/patient/connexion",
		map[string]string{"clinique": clinique, "numero": numero, "code": code}, nil)
}

func TestEspacePatient(t *testing.T) {
	srv, _ := preparer(t)
	acc := connecte(t, srv.URL, "accueil")
	id := creerJosephine(t, acc, srv.URL)
	acces := fmt.Sprintf("%s/api/patients/%d/acces", srv.URL, int64(id))

	var etat struct {
		Acces        *struct{ Actif bool } `json:"acces"`
		CodeClinique string                `json:"codeClinique"`
	}
	if st := envoyerJSON(t, acc, "GET", acces, nil, &etat); st != http.StatusOK || etat.Acces != nil || etat.CodeClinique != "demo" {
		t.Fatalf("avant l'accès : %d %+v", st, etat)
	}
	var fiche struct {
		Code    string `json:"code"`
		Patient struct {
			Numero string `json:"numero"`
		} `json:"patient"`
	}
	if st := envoyerJSON(t, acc, "POST", acces, nil, &fiche); st != http.StatusCreated || len(fiche.Code) != 9 {
		t.Fatalf("code : %d %+v", st, fiche)
	}
	numero := fiche.Patient.Numero

	// Un rendez-vous demain, pour le voir dans l'espace.
	var ref struct {
		Medecins []struct {
			ID int64 `json:"id"`
		} `json:"medecins"`
	}
	envoyerJSON(t, acc, "GET", srv.URL+"/api/accueil/references", nil, &ref)
	demain := time.Now().AddDate(0, 0, 1).Format("2006-01-02")
	if st := envoyerJSON(t, acc, "POST", srv.URL+"/api/accueil/rendez-vous", map[string]any{"patientId": id,
		"debut": demain + "T10:00", "duree": 20, "medecinId": ref.Medecins[0].ID, "motif": "Contrôle"}, nil); st != http.StatusCreated {
		t.Fatalf("rendez-vous : %d", st)
	}

	// Le patient tape son code en minuscules, sans tiret.
	pat := nouveauClient()
	if st := connecterPatient(t, pat, srv.URL, "demo", strings.ToLower(numero), strings.ToLower(strings.ReplaceAll(fiche.Code, "-", ""))); st != http.StatusOK {
		t.Fatalf("connexion du patient : %d", st)
	}
	// Numéro tapé sans tirets, ou avec des espaces : accepté aussi.
	for _, n := range []string{strings.ReplaceAll(numero, "-", ""), strings.ReplaceAll(strings.ToLower(numero), "-", " ")} {
		if st := connecterPatient(t, nouveauClient(), srv.URL, "demo", n, fiche.Code); st != http.StatusOK {
			t.Fatalf("connexion avec le numéro %q : %d", n, st)
		}
	}
	var dossier struct {
		Prochains []struct {
			Debut string `json:"debut"`
		} `json:"prochains"`
		Resultats   []any `json:"resultats"`
		Ordonnances []any `json:"ordonnances"`
		Factures    []any `json:"factures"`
	}
	if st := envoyerJSON(t, pat, "GET", srv.URL+"/api/patient/dossier", nil, &dossier); st != http.StatusOK ||
		len(dossier.Prochains) != 1 || dossier.Prochains[0].Debut != demain+"T10:00" || dossier.Resultats == nil {
		t.Fatalf("dossier : %d %+v", st, dossier)
	}

	// Le patient ne touche pas aux pages de la clinique, ni le personnel
	// à l'espace patient.
	if s := statut(t, pat, srv.URL+"/api/patients"); s != http.StatusUnauthorized {
		t.Fatalf("patient sur les pages de la clinique : %d", s)
	}
	if s := statut(t, acc, srv.URL+"/api/patient/dossier"); s != http.StatusUnauthorized {
		t.Fatalf("personnel sur l'espace patient : %d", s)
	}
	if s := statut(t, pat, srv.URL+"/api/patient/factures/1"); s != http.StatusNotFound {
		t.Fatalf("facture d'un autre : %d", s)
	}

	// Un nouveau code ferme la session et remplace l'ancien.
	ancien := fiche.Code
	envoyerJSON(t, acc, "POST", acces, nil, &fiche)
	if s := statut(t, pat, srv.URL+"/api/patient/dossier"); s != http.StatusUnauthorized {
		t.Fatalf("session après un nouveau code : %d", s)
	}
	if st := connecterPatient(t, nouveauClient(), srv.URL, "demo", numero, ancien); st != http.StatusUnauthorized {
		t.Fatalf("ancien code : %d", st)
	}

	// Cinq codes faux bloquent l'accès, même avec le bon code.
	for i := 1; i < 5; i++ {
		connecterPatient(t, nouveauClient(), srv.URL, "demo", numero, "AAAA-AAAA")
	}
	if st := connecterPatient(t, nouveauClient(), srv.URL, "demo", numero, "AAAA-AAAA"); st != http.StatusTooManyRequests {
		t.Fatalf("blocage : %d", st)
	}
	if st := connecterPatient(t, nouveauClient(), srv.URL, "demo", numero, fiche.Code); st != http.StatusTooManyRequests {
		t.Fatalf("bon code pendant le blocage : %d", st)
	}

	// Accès retiré.
	if st := envoyerJSON(t, acc, "DELETE", acces, nil, nil); st != http.StatusNoContent {
		t.Fatalf("retrait : %d", st)
	}
	envoyerJSON(t, acc, "GET", acces, nil, &etat)
	if etat.Acces == nil || etat.Acces.Actif {
		t.Fatalf("après le retrait : %+v", etat)
	}

	// Le journal garde la trace.
	var journal []struct {
		Action string `json:"action"`
	}
	envoyerJSON(t, connecte(t, srv.URL, "directeur"), "GET", srv.URL+"/api/journal", nil, &journal)
	vues := map[string]bool{}
	for _, e := range journal {
		vues[e.Action] = true
	}
	for _, a := range []string{"acces_patient", "connexion_patient", "echec_connexion_patient", "retrait_acces_patient"} {
		if !vues[a] {
			t.Fatalf("journal sans %s", a)
		}
	}
}

func TestEspacePatientEnLigne(t *testing.T) {
	local, srvLocal, adminLocal := serveurDeTest(t, false)
	_, srvEnLigne, adminEnLigne := serveurDeTest(t, true)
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
	if r := connecter(t, acc, srvLocal.URL, "sg2026", "accueil1", "accueil2026"); r.StatusCode != http.StatusOK {
		t.Fatalf("connexion de l'accueil : %d", r.StatusCode)
	}
	id := creerJosephine(t, acc, srvLocal.URL)
	var fiche struct {
		Code           string `json:"code"`
		AdresseEnLigne string `json:"adresseEnLigne"`
		Patient        struct {
			Numero string `json:"numero"`
		} `json:"patient"`
	}
	envoyerJSON(t, acc, "POST", fmt.Sprintf("%s/api/patients/%d/acces", srvLocal.URL, int64(id)), nil, &fiche)
	if fiche.AdresseEnLigne != srvEnLigne.URL {
		t.Fatalf("adresse en ligne sur la fiche : %+v", fiche)
	}

	// Avant l'envoi, le serveur en ligne ne connaît pas l'accès.
	if st := connecterPatient(t, nouveauClient(), srvEnLigne.URL, "sg2026", fiche.Patient.Numero, fiche.Code); st != http.StatusUnauthorized {
		t.Fatalf("avant l'envoi : %d", st)
	}
	local.Synchroniser(context.Background())
	pat := nouveauClient()
	if st := connecterPatient(t, pat, srvEnLigne.URL, "sg2026", fiche.Patient.Numero, fiche.Code); st != http.StatusOK {
		t.Fatalf("connexion en ligne : %d", st)
	}
	var moi struct {
		Patient struct {
			NomComplet string `json:"nomComplet"`
		} `json:"patient"`
		MisAJourLe string `json:"misAJourLe"`
	}
	if st := envoyerJSON(t, pat, "GET", srvEnLigne.URL+"/api/patient/moi", nil, &moi); st != http.StatusOK ||
		moi.Patient.NomComplet != "MBUYI KALENGA JOSÉPHINE" || moi.MisAJourLe == "" {
		t.Fatalf("moi en ligne : %d %+v", st, moi)
	}
	if s := statut(t, pat, srvEnLigne.URL+"/api/patient/dossier"); s != http.StatusOK {
		t.Fatalf("dossier en ligne : %d", s)
	}

	// La session en ligne ne part pas vers la clinique, et un nouvel envoi
	// ne la ferme pas.
	local.Synchroniser(context.Background())
	if s := statut(t, pat, srvEnLigne.URL+"/api/patient/dossier"); s != http.StatusOK {
		t.Fatalf("dossier après un nouvel envoi : %d", s)
	}

	// Clinique suspendue : l'espace ferme aussi.
	envoyerJSON(t, adminEnLigne, "POST", srvEnLigne.URL+"/api/admin/abonnements/sg2026/suspension",
		map[string]any{"suspendue": true, "motif": "abonnement impayé"}, nil)
	if s := statut(t, pat, srvEnLigne.URL+"/api/patient/dossier"); s != http.StatusForbidden {
		t.Fatalf("espace d'une clinique suspendue : %d", s)
	}
}
