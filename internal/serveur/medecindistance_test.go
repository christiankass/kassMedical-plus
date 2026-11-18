package serveur

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/appel"
	"github.com/christiankass/kassmedical-plus/internal/relais"
	"github.com/christiankass/kassmedical-plus/internal/totp"
)

func TestTrouverRouteMedecin(t *testing.T) {
	for _, c := range []struct {
		methode, chemin string
		ok              bool
		quoi            string
		id              int64
	}{
		{"GET", "/api/consultations", true, "", 0},
		{"GET", "/api/consultations/12", true, "consultation", 12},
		{"POST", "/api/consultations/12/examens/7/annulation", true, "consultation", 12},
		{"POST", "/api/teleconsultations/5/debut", true, "rendez-vous", 5},
		{"GET", "/api/ordonnances/3", true, "ordonnance", 3},
		{"POST", "/api/consultations", false, "", 0},      // consultation au cabinet
		{"GET", "/api/consultations/abc", false, "", 0},   // pas un nombre
		{"GET", "/api/consultations/0", false, "", 0},     // pas d'identifiant 0
		{"DELETE", "/api/consultations/12", false, "", 0}, // méthode inconnue
		{"GET", "/api/patients/12", false, "", 0},         // dossier complet
		{"GET", "/api/consultations/12/../../patients", false, "", 0},
	} {
		rt, id, ok := trouverRouteMedecin(c.methode, c.chemin)
		if ok != c.ok || (ok && (rt.quoi != c.quoi || id != c.id)) {
			t.Errorf("%s %s : %v %q %d", c.methode, c.chemin, ok, rt.quoi, id)
		}
	}
}

// TestMedecinDepuisChezLui : le médecin se connecte au serveur en ligne
// (mot de passe + code du téléphone) et fait sa téléconsultation. Chaque
// demande est faite par le serveur de la clinique ; la copie en ligne
// n'est jamais modifiée directement.
func TestMedecinDepuisChezLui(t *testing.T) {
	local, srvLocal, adminLocal := serveurDeTest(t, false)
	enLigne, srvEnLigne, adminEnLigne := serveurDeTest(t, true)
	enLigne.Appels = appel.NouveauAvecSecret([]byte("0123456789abcdef0123456789abcdef"))
	enLigne.Relais = relais.Nouveau()
	avant := relais.DelaiPrise
	relais.DelaiPrise = time.Second
	defer func() { relais.DelaiPrise = avant }()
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
	for _, c := range []map[string]any{
		{"identifiant": "accueil1", "nomComplet": "A. Mukendi", "role": "accueil", "motDePasse": "accueil2026"},
		{"identifiant": "dr.kabila", "nomComplet": "Dr Kabila", "role": "medecin", "motDePasse": "medecin2026"},
		{"identifiant": "dr.mbuyi", "nomComplet": "Dr Mbuyi", "role": "medecin", "motDePasse": "medecin2026"},
		{"identifiant": "infirmier1", "nomComplet": "C. Ilunga", "role": "infirmier", "motDePasse": "infirmier2026"},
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
	var refs struct {
		Medecins []struct {
			ID         int64  `json:"id"`
			NomComplet string `json:"nomComplet"`
		} `json:"medecins"`
	}
	envoyerJSON(t, acc, "GET", srvLocal.URL+"/api/accueil/references", nil, &refs)
	ids := map[string]int64{}
	for _, m := range refs.Medecins {
		ids[m.NomComplet] = m.ID
	}
	patient := int64(creerJosephine(t, acc, srvLocal.URL))
	type rdv struct {
		ID int64 `json:"id"`
	}
	var rdvKabila, rdvMbuyi rdv
	debut := time.Now().Format("2006-01-02T15:04")
	envoyerJSON(t, acc, "POST", srvLocal.URL+"/api/accueil/rendez-vous", map[string]any{"patientId": patient,
		"debut": debut, "medecinId": ids["Dr Kabila"], "typeConsultationId": typ.ID, "teleconsultation": true}, &rdvKabila)
	envoyerJSON(t, acc, "POST", srvLocal.URL+"/api/accueil/rendez-vous", map[string]any{"patientId": patient,
		"debut": time.Now().Add(time.Hour).Format("2006-01-02T15:04"), "medecinId": ids["Dr Mbuyi"], "typeConsultationId": typ.ID,
		"teleconsultation": true}, &rdvMbuyi)
	if rdvKabila.ID == 0 || rdvMbuyi.ID == 0 {
		t.Fatalf("rendez-vous : %+v %+v", rdvKabila, rdvMbuyi)
	}
	ctx, arreter := context.WithCancel(context.Background())
	defer arreter()
	local.Synchroniser(ctx)

	kabila := map[string]string{"clinique": "sg2026", "identifiant": "dr.kabila", "motDePasse": "medecin2026"}
	type etape struct {
		Etape struct {
			Jeton  string `json:"jeton"`
			Secret string `json:"secret"`
		} `json:"etape"`
	}

	// Tant que le directeur ne l'a pas ouvert, le médecin n'entre pas.
	if st := envoyerJSON(t, nouveauClient(), "POST", srvEnLigne.URL+"/api/connexion", kabila, nil); st != http.StatusForbidden {
		t.Fatalf("médecin, accès fermé : %d", st)
	}
	if st := envoyerJSON(t, dir, "PUT", srvLocal.URL+"/api/parametres/medecins-distance", map[string]bool{"autorise": true}, nil); st != http.StatusNoContent {
		t.Fatalf("ouverture : %d", st)
	}
	local.Synchroniser(ctx)
	// L'infirmier reste dehors ; le directeur aussi (son accès est un autre choix).
	if st := envoyerJSON(t, nouveauClient(), "POST", srvEnLigne.URL+"/api/connexion",
		map[string]string{"clinique": "sg2026", "identifiant": "infirmier1", "motDePasse": "infirmier2026"}, nil); st != http.StatusForbidden {
		t.Fatalf("infirmier à distance : %d", st)
	}
	if st := envoyerJSON(t, nouveauClient(), "POST", srvEnLigne.URL+"/api/connexion",
		map[string]string{"clinique": "sg2026", "identifiant": "directeur", "motDePasse": "direction2026"}, nil); st != http.StatusForbidden {
		t.Fatalf("directeur, son accès fermé : %d", st)
	}

	// Connexion du médecin : mot de passe, puis code du téléphone.
	med := nouveauClient()
	var e etape
	if st := envoyerJSON(t, med, "POST", srvEnLigne.URL+"/api/connexion", kabila, &e); st != http.StatusOK || e.Etape.Secret == "" {
		t.Fatalf("mot de passe du médecin : %d %+v", st, e)
	}
	bon, _ := totp.Code(e.Etape.Secret, time.Now())
	var moi struct {
		Modules []struct {
			ID string `json:"id"`
		} `json:"modules"`
		Distance *struct {
			Medecin bool `json:"medecin"`
		} `json:"distance"`
	}
	if st := envoyerJSON(t, med, "POST", srvEnLigne.URL+"/api/connexion/code", map[string]string{"jeton": e.Etape.Jeton, "code": bon}, &moi); st != http.StatusOK {
		t.Fatalf("code du médecin : %d", st)
	}
	if moi.Distance == nil || !moi.Distance.Medecin || len(moi.Modules) != 1 || moi.Modules[0].ID != "consultations" {
		t.Fatalf("moi du médecin à distance : %+v", moi)
	}

	// Le serveur de la clinique n'est pas encore à l'écoute : rien n'est fait.
	if st := envoyerJSON(t, med, "GET", srvEnLigne.URL+"/api/consultations", nil, nil); st != http.StatusServiceUnavailable {
		t.Fatalf("clinique pas à l'écoute : %d", st)
	}
	go local.RelayerMedecinsEnBoucle(ctx)

	// Seulement ses téléconsultations.
	var tableau struct {
		AVoir             []any `json:"aVoir"`
		Avis              []any `json:"avis"`
		Teleconsultations []struct {
			ID int64 `json:"id"`
		} `json:"teleconsultations"`
	}
	if st := envoyerJSON(t, med, "GET", srvEnLigne.URL+"/api/consultations", nil, &tableau); st != http.StatusOK {
		t.Fatalf("tableau : %d", st)
	}
	if len(tableau.Teleconsultations) != 1 || tableau.Teleconsultations[0].ID != rdvKabila.ID || len(tableau.AVoir) != 0 ||
		tableau.Avis == nil {
		t.Fatalf("téléconsultations du médecin : %+v", tableau)
	}
	for _, u := range []string{"/api/patients", "/api/caisse", "/api/accueil/agenda", "/api/journal"} {
		if s := statut(t, med, srvEnLigne.URL+u); s != http.StatusForbidden {
			t.Fatalf("%s à distance : %d", u, s)
		}
	}
	if st := envoyerJSON(t, med, "POST", srvEnLigne.URL+"/api/teleconsultations/"+itoa(rdvMbuyi.ID)+"/debut", nil, nil); st != http.StatusForbidden {
		t.Fatalf("téléconsultation d'un confrère : %d", st)
	}

	// Il commence la sienne : la consultation est créée à la clinique.
	var c struct {
		ID int64 `json:"id"`
	}
	if st := envoyerJSON(t, med, "POST", srvEnLigne.URL+"/api/teleconsultations/"+itoa(rdvKabila.ID)+"/debut", nil, &c); st != http.StatusCreated {
		t.Fatalf("début à distance : %d", st)
	}
	medLocal := nouveauClient()
	connecter(t, medLocal, srvLocal.URL, "sg2026", "dr.kabila", "medecin2026")
	if s := statut(t, medLocal, srvLocal.URL+"/api/consultations/"+itoa(c.ID)); s != http.StatusOK {
		t.Fatalf("consultation absente de la clinique : %d", s)
	}
	// L'appel : invitation demandée par la clinique au serveur en ligne.
	var adresse struct {
		Adresse string `json:"adresse"`
	}
	if st := envoyerJSON(t, med, "POST", srvEnLigne.URL+"/api/consultations/"+itoa(c.ID)+"/appel", nil, &adresse); st != http.StatusOK ||
		!strings.HasPrefix(adresse.Adresse, srvEnLigne.URL+"/#/appel/") {
		t.Fatalf("appel depuis chez lui : %d %+v", st, adresse)
	}
	// Notes, diagnostic, ordonnance, clôture : tout à distance.
	if st := envoyerJSON(t, med, "PUT", srvEnLigne.URL+"/api/consultations/"+itoa(c.ID), map[string]string{
		"plainte": "Toux", "conduite": "Repos et beaucoup d'eau."}, nil); st >= 300 {
		t.Fatalf("notes : %d", st)
	}
	if st := envoyerJSON(t, med, "PUT", srvEnLigne.URL+"/api/consultations/"+itoa(c.ID)+"/diagnostics",
		[]map[string]any{{"code": "", "libelle": "Bronchite aiguë", "principal": true}}, nil); st >= 300 {
		t.Fatalf("diagnostic : %d", st)
	}
	var ord struct {
		ID int64 `json:"id"`
	}
	if st := envoyerJSON(t, med, "PUT", srvEnLigne.URL+"/api/consultations/"+itoa(c.ID)+"/ordonnance", []map[string]any{
		{"libelle": "Paracétamol 500 mg", "posologie": "1 cp 3 fois par jour", "duree": "3 jours", "quantite": 9},
	}, &ord); st >= 300 || ord.ID == 0 {
		t.Fatalf("ordonnance : %d %+v", st, ord)
	}
	if s := statut(t, med, srvEnLigne.URL+"/api/ordonnances/"+itoa(ord.ID)); s != http.StatusOK {
		t.Fatalf("ordonnance à imprimer : %d", s)
	}
	var lu struct {
		Consultation struct {
			Plainte     string `json:"plainte"`
			Diagnostics []struct {
				Libelle string `json:"libelle"`
			} `json:"diagnostics"`
		} `json:"consultation"`
	}
	envoyerJSON(t, medLocal, "GET", srvLocal.URL+"/api/consultations/"+itoa(c.ID), nil, &lu)
	if lu.Consultation.Plainte != "Toux" || len(lu.Consultation.Diagnostics) != 1 {
		t.Fatalf("écrit à la clinique : %+v", lu)
	}
	if st := envoyerJSON(t, med, "POST", srvEnLigne.URL+"/api/consultations/"+itoa(c.ID)+"/cloture", map[string]bool{"sortir": true}, nil); st != http.StatusOK {
		t.Fatalf("clôture à distance : %d", st)
	}

	// Le journal de la clinique garde la trace, avec l'adresse du médecin.
	var journal []struct {
		Identifiant string `json:"identifiant"`
		Action      string `json:"action"`
	}
	envoyerJSON(t, dir, "GET", srvLocal.URL+"/api/journal", nil, &journal)
	vu := false
	for _, j := range journal {
		if j.Identifiant == "dr.kabila" && j.Action == "cloture_consultation" {
			vu = true
		}
	}
	if !vu {
		t.Fatalf("clôture absente du journal de la clinique : %+v", journal)
	}

	// Le directeur ferme l'accès : la clinique refuse aussitôt, même avant
	// que la copie en ligne le sache.
	if st := envoyerJSON(t, dir, "PUT", srvLocal.URL+"/api/parametres/medecins-distance", map[string]bool{"autorise": false}, nil); st != http.StatusNoContent {
		t.Fatalf("fermeture : %d", st)
	}
	if st := envoyerJSON(t, med, "GET", srvEnLigne.URL+"/api/consultations/"+itoa(c.ID), nil, nil); st != http.StatusForbidden {
		t.Fatalf("après fermeture : %d", st)
	}
}
