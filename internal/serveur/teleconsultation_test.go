package serveur

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/appel"
)

// TestTeleconsultation suit une téléconsultation de bout en bout : prise
// du rendez-vous, facture payée avant l'appel, invitations du médecin
// (serveur de la clinique) et du patient (serveur en ligne), échange des
// messages de l'appel, puis compte rendu dans l'espace patient.
func TestTeleconsultation(t *testing.T) {
	local, srvLocal, adminLocal := serveurDeTest(t, false)
	enLigne, srvEnLigne, adminEnLigne := serveurDeTest(t, true)
	enLigne.Appels = appel.NouveauAvecSecret([]byte("0123456789abcdef0123456789abcdef"))
	creerCliniqueTest(t, srvLocal, adminLocal)
	var ab map[string]string
	envoyerJSON(t, adminEnLigne, "POST", srvEnLigne.URL+"/api/admin/abonnements",
		map[string]string{"code": "sg2026", "nom": "Clinique Sainte-Grâce"}, &ab)
	dir := nouveauClient()
	connecter(t, dir, srvLocal.URL, "sg2026", "directeur", "direction2026")
	for _, c := range []map[string]any{
		{"identifiant": "accueil1", "nomComplet": "A. Mukendi", "role": "accueil", "motDePasse": "accueil2026"},
		{"identifiant": "dr.kabila", "nomComplet": "Dr Kabila", "role": "medecin", "motDePasse": "medecin2026"},
	} {
		if st := envoyerJSON(t, dir, "POST", srvLocal.URL+"/api/parametres/personnel", c, nil); st != http.StatusCreated {
			t.Fatalf("compte %v : %d", c["identifiant"], st)
		}
	}
	var typ struct {
		ID int64 `json:"id"`
	}
	envoyerJSON(t, dir, "POST", srvLocal.URL+"/api/parametres/types-consultation",
		map[string]any{"nom": "Téléconsultation", "prix": 20000, "actif": true}, &typ)
	acc := nouveauClient()
	connecter(t, acc, srvLocal.URL, "sg2026", "accueil1", "accueil2026")
	med := nouveauClient()
	connecter(t, med, srvLocal.URL, "sg2026", "dr.kabila", "medecin2026")
	var refs struct {
		Medecins []struct {
			ID int64 `json:"id"`
		} `json:"medecins"`
	}
	envoyerJSON(t, acc, "GET", srvLocal.URL+"/api/accueil/references", nil, &refs)
	medecin := refs.Medecins[0].ID
	patient := int64(creerJosephine(t, acc, srvLocal.URL))

	// Rendez-vous en téléconsultation, sans code d'accès encore : l'accueil
	// est prévenu. La facture est faite tout de suite.
	var rdv struct {
		ID               int64  `json:"id"`
		Prix             int64  `json:"prix"`
		SansAccesPatient bool   `json:"sansAccesPatient"`
		Facture          string `json:"facture"`
	}
	debut := time.Now().Format("2006-01-02T15:04")
	if st := envoyerJSON(t, acc, "POST", srvLocal.URL+"/api/accueil/rendez-vous", map[string]any{"patientId": patient,
		"debut": debut, "medecinId": medecin, "typeConsultationId": typ.ID, "teleconsultation": true}, &rdv); st != http.StatusCreated ||
		rdv.Prix != 20000 || !rdv.SansAccesPatient || !strings.HasPrefix(rdv.Facture, "F") {
		t.Fatalf("rendez-vous : %d %+v", st, rdv)
	}
	var fiche struct {
		Code    string `json:"code"`
		Patient struct {
			Numero string `json:"numero"`
		} `json:"patient"`
	}
	envoyerJSON(t, acc, "POST", fmt.Sprintf("%s/api/patients/%d/acces", srvLocal.URL, patient), nil, &fiche)

	// Le médecin commence la téléconsultation.
	var c struct {
		ID int64 `json:"id"`
	}
	if st := envoyerJSON(t, med, "POST", srvLocal.URL+"/api/teleconsultations/"+itoa(rdv.ID)+"/debut", nil, &c); st != http.StatusCreated {
		t.Fatalf("début : %d", st)
	}
	var lecture struct {
		Teleconsultation struct {
			RendezVousID int64 `json:"rendezVousId"`
			Paiement     struct {
				Paye  bool  `json:"paye"`
				Reste int64 `json:"reste"`
			} `json:"paiement"`
		} `json:"teleconsultation"`
	}
	envoyerJSON(t, med, "GET", srvLocal.URL+"/api/consultations/"+itoa(c.ID), nil, &lecture)
	if lecture.Teleconsultation.RendezVousID != rdv.ID || lecture.Teleconsultation.Paiement.Paye || lecture.Teleconsultation.Paiement.Reste != 20000 {
		t.Fatalf("consultation : %+v", lecture)
	}
	// Le passage du jour ne refait pas payer la consultation.
	var tableau struct {
		Elements []struct {
			Source string `json:"source"`
		} `json:"elements"`
	}
	envoyerJSON(t, dir, "GET", srvLocal.URL+"/api/caisse/patients/"+itoa(patient), nil, &tableau)
	if len(tableau.Elements) != 0 {
		t.Fatalf("encore à facturer : %+v", tableau)
	}

	// Sans liaison, pas d'appel.
	var adresse struct {
		Adresse string `json:"adresse"`
	}
	if st := envoyerJSON(t, med, "POST", srvLocal.URL+"/api/consultations/"+itoa(c.ID)+"/appel", nil, nil); st != http.StatusBadRequest {
		t.Fatalf("appel sans liaison : %d", st)
	}
	if st := envoyerJSON(t, adminLocal, "PUT", srvLocal.URL+"/api/admin/cliniques/sg2026/liaison",
		map[string]string{"adresse": srvEnLigne.URL, "cle": ab["cle"]}, nil); st != http.StatusOK {
		t.Fatalf("liaison : %d", st)
	}
	if st := envoyerJSON(t, med, "POST", srvLocal.URL+"/api/consultations/"+itoa(c.ID)+"/appel", nil, &adresse); st != http.StatusOK ||
		!strings.HasPrefix(adresse.Adresse, srvEnLigne.URL+"/#/appel/") {
		t.Fatalf("appel du médecin : %d %+v", st, adresse)
	}
	jetonMedecin := strings.TrimPrefix(adresse.Adresse, srvEnLigne.URL+"/#/appel/")

	// Le patient, chez lui : pas d'appel avant d'avoir payé.
	ctx := context.Background()
	local.Synchroniser(ctx)
	pat := nouveauClient()
	if st := connecterPatient(t, pat, srvEnLigne.URL, "sg2026", fiche.Patient.Numero, fiche.Code); st != http.StatusOK {
		t.Fatalf("connexion du patient : %d", st)
	}
	var dossier struct {
		Prochains []struct {
			ID               int64 `json:"id"`
			Teleconsultation bool  `json:"teleconsultation"`
			APayer           *struct {
				FactureID int64 `json:"factureId"`
			} `json:"aPayer"`
		} `json:"prochains"`
	}
	envoyerJSON(t, pat, "GET", srvEnLigne.URL+"/api/patient/dossier", nil, &dossier)
	if len(dossier.Prochains) != 1 || !dossier.Prochains[0].Teleconsultation || dossier.Prochains[0].APayer == nil {
		t.Fatalf("dossier en ligne : %+v", dossier)
	}
	rejoindre := srvEnLigne.URL + "/api/patient/rendez-vous/" + itoa(rdv.ID) + "/appel"
	if st := envoyerJSON(t, pat, "POST", rejoindre, nil, nil); st != http.StatusPaymentRequired {
		t.Fatalf("appel avant paiement : %d", st)
	}
	// Payé à la caisse ; la copie arrive en ligne.
	if st := envoyerJSON(t, dir, "POST", srvLocal.URL+"/api/caisse/factures/"+itoa(dossier.Prochains[0].APayer.FactureID)+"/paiements",
		map[string]any{"mode": "especes", "recu": 20000}, nil); st != http.StatusCreated {
		t.Fatalf("paiement : %d", st)
	}
	local.Synchroniser(ctx)
	if st := envoyerJSON(t, pat, "POST", rejoindre, nil, &adresse); st != http.StatusOK || !strings.HasPrefix(adresse.Adresse, "/#/appel/") {
		t.Fatalf("appel du patient : %d %+v", st, adresse)
	}
	jetonPatient := strings.TrimPrefix(adresse.Adresse, "/#/appel/")

	// Chacun voit l'autre dans la page de l'appel.
	var infos struct {
		Role  string `json:"role"`
		Autre string `json:"autre"`
	}
	envoyerJSON(t, nouveauClient(), "GET", srvEnLigne.URL+"/api/appel/"+jetonMedecin, nil, &infos)
	if infos.Role != "medecin" || !strings.Contains(infos.Autre, "MBUYI") && !strings.Contains(strings.ToUpper(infos.Autre), "MBUYI") {
		t.Fatalf("infos du médecin : %+v", infos)
	}
	envoyerJSON(t, nouveauClient(), "GET", srvEnLigne.URL+"/api/appel/"+jetonPatient, nil, &infos)
	if infos.Role != "patient" || infos.Autre != "Dr Kabila" {
		t.Fatalf("infos du patient : %+v", infos)
	}
	if st := envoyerJSON(t, nouveauClient(), "GET", srvEnLigne.URL+"/api/appel/faux.jeton", nil, nil); st != http.StatusForbidden {
		t.Fatalf("faux lien : %d", st)
	}
	// L'offre du médecin arrive au patient.
	if st := envoyerJSON(t, nouveauClient(), "POST", srvEnLigne.URL+"/api/appel/"+jetonMedecin+"/messages",
		map[string]any{"type": "offre", "donnees": map[string]string{"id": "a1", "sdp": "v=0"}}, nil); st != http.StatusOK {
		t.Fatalf("offre : %d", st)
	}
	var etat struct {
		Messages []struct {
			Type string `json:"type"`
		} `json:"messages"`
	}
	envoyerJSON(t, nouveauClient(), "GET", srvEnLigne.URL+"/api/appel/"+jetonPatient+"/messages?apres=0", nil, &etat)
	if len(etat.Messages) != 1 || etat.Messages[0].Type != "offre" {
		t.Fatalf("messages du patient : %+v", etat)
	}
	// Le patient ne termine pas l'appel à la place du médecin.
	if st := envoyerJSON(t, nouveauClient(), "POST", srvEnLigne.URL+"/api/appel/"+jetonPatient+"/messages",
		map[string]any{"type": "fin"}, nil); st != http.StatusBadRequest {
		t.Fatalf("fin par le patient : %d", st)
	}

	// Fin de la consultation : conseils, diagnostic, puis clôture. Le
	// compte rendu apparaît dans l'espace patient.
	envoyerJSON(t, med, "PUT", srvLocal.URL+"/api/consultations/"+itoa(c.ID), map[string]string{
		"plainte": "Fièvre depuis 2 jours", "conduite": "Boire beaucoup d'eau, revenir si la fièvre dure."}, nil)
	envoyerJSON(t, med, "PUT", srvLocal.URL+"/api/consultations/"+itoa(c.ID)+"/diagnostics",
		[]map[string]any{{"code": "", "libelle": "Syndrome grippal", "principal": true}}, nil)
	if st := envoyerJSON(t, med, "POST", srvLocal.URL+"/api/consultations/"+itoa(c.ID)+"/cloture", map[string]bool{"sortir": true}, nil); st != http.StatusOK {
		t.Fatalf("clôture : %d", st)
	}
	if st := envoyerJSON(t, med, "POST", srvLocal.URL+"/api/consultations/"+itoa(c.ID)+"/appel", nil, nil); st != http.StatusBadRequest {
		t.Fatalf("appel après clôture : %d", st)
	}
	local.Synchroniser(ctx)
	var d2 struct {
		Teleconsultations []struct {
			Diagnostics []string `json:"diagnostics"`
			Conseils    string   `json:"conseils"`
			Medecin     string   `json:"medecin"`
		} `json:"teleconsultations"`
	}
	envoyerJSON(t, pat, "GET", srvEnLigne.URL+"/api/patient/dossier", nil, &d2)
	if len(d2.Teleconsultations) != 1 || d2.Teleconsultations[0].Diagnostics[0] != "Syndrome grippal" ||
		!strings.HasPrefix(d2.Teleconsultations[0].Conseils, "Boire") || d2.Teleconsultations[0].Medecin != "Dr Kabila" {
		t.Fatalf("compte rendu en ligne : %+v", d2)
	}
}

// TestTeleconsultationAnnulee : la facture pas encore payée part avec le
// rendez-vous, et revient s'il est rétabli.
func TestTeleconsultationAnnulee(t *testing.T) {
	srv, _ := preparer(t)
	acc := connecte(t, srv.URL, "accueil")
	dir := connecte(t, srv.URL, "directeur")
	var typ struct {
		ID int64 `json:"id"`
	}
	envoyerJSON(t, dir, "POST", srv.URL+"/api/parametres/types-consultation",
		map[string]any{"nom": "Téléconsultation", "prix": 15000, "actif": true}, &typ)
	var refs struct {
		Medecins []struct {
			ID int64 `json:"id"`
		} `json:"medecins"`
	}
	envoyerJSON(t, acc, "GET", srv.URL+"/api/accueil/references", nil, &refs)
	patient := int64(creerJosephine(t, acc, srv.URL))
	var rdv struct {
		ID      int64  `json:"id"`
		Facture string `json:"facture"`
	}
	demain := time.Now().AddDate(0, 0, 1).Format("2006-01-02") + "T10:00"
	envoyerJSON(t, acc, "POST", srv.URL+"/api/accueil/rendez-vous", map[string]any{"patientId": patient, "debut": demain,
		"medecinId": refs.Medecins[0].ID, "typeConsultationId": typ.ID, "teleconsultation": true}, &rdv)
	if rdv.Facture == "" {
		t.Fatalf("facture : %+v", rdv)
	}
	statutFacture := func() string {
		var l []struct {
			Numero string `json:"numero"`
			Statut string `json:"statut"`
		}
		envoyerJSON(t, dir, "GET", srv.URL+"/api/caisse/factures?q="+rdv.Facture, nil, &l)
		for _, f := range l {
			if f.Numero == rdv.Facture {
				return f.Statut
			}
		}
		return ""
	}
	statut := func(s string) {
		t.Helper()
		if st := envoyerJSON(t, acc, "PUT", srv.URL+"/api/accueil/rendez-vous/"+itoa(rdv.ID)+"/statut", map[string]string{"statut": s}, nil); st >= 300 {
			t.Fatalf("statut %s : %d", s, st)
		}
	}
	statut("annule")
	if s := statutFacture(); s != "annulee" {
		t.Fatalf("facture après annulation : %q", s)
	}
	statut("prevu")
	var l []struct {
		Statut string `json:"statut"`
	}
	envoyerJSON(t, dir, "GET", srv.URL+"/api/caisse/factures?etat=dues", nil, &l)
	if len(l) != 1 {
		t.Fatalf("facture refaite : %+v", l)
	}
}
