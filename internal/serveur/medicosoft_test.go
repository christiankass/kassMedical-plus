package serveur

import (
	"net/http"
	"testing"

	"github.com/christiankass/kassmedical-plus/internal/medicosoft/medicosofttest"
)

func TestImportMedicoSoft(t *testing.T) {
	srv, _ := preparer(t)
	dir := connecte(t, srv.URL, "directeur")
	acc := connecte(t, srv.URL, "accueil")
	url := srv.URL + "/api/parametres/import/medicosoft?nom=cpap.psc"
	psc := medicosofttest.Fabriquer(medicosofttest.Exemple("2099-01-01 10:00:00"))
	bin := "application/octet-stream"

	// Réservé au directeur, et seulement en octet-stream (pas un formulaire).
	if st := envoyerFichierTest(t, acc, url+"&essai=1", bin, psc, nil); st != http.StatusForbidden {
		t.Fatalf("accueil : %d", st)
	}
	if st := envoyerFichierTest(t, dir, url+"&essai=1", "text/plain", psc, nil); st != http.StatusUnsupportedMediaType {
		t.Fatalf("text/plain : %d", st)
	}
	var e map[string]any
	if st := envoyerFichierTest(t, dir, url+"&essai=1", bin, []byte("pas une sauvegarde"), &e); st != http.StatusBadRequest {
		t.Fatalf("fichier faux : %d %v", st, e)
	}

	type compte struct{ Total, Repris, Deja int }
	var rap struct {
		Essai         bool
		Clinique      string
		Patients      compte
		Consultations compte
		Examens       compte
	}
	if st := envoyerFichierTest(t, dir, url+"&essai=1", bin, psc, &rap); st != http.StatusOK || !rap.Essai ||
		rap.Clinique != "CLINIQUE DE TEST" || rap.Patients.Repris != 2 || rap.Consultations.Repris != 2 {
		t.Fatalf("essai : %d %+v", st, rap)
	}
	if st := envoyerFichierTest(t, dir, url, bin, psc, &rap); st != http.StatusOK || rap.Essai || rap.Examens.Repris != 3 {
		t.Fatalf("import : %d %+v", st, rap)
	}
	if st := envoyerFichierTest(t, dir, url, bin, psc, &rap); st != http.StatusOK || rap.Patients.Repris != 0 || rap.Consultations.Deja != 2 {
		t.Fatalf("2e import : %d %+v", st, rap)
	}

	// Les patients repris se retrouvent par leur ancien numéro, et la
	// reprise est au journal.
	var liste []map[string]any
	if st := envoyerJSON(t, acc, "GET", srv.URL+"/api/patients?q=CPAP23000001", nil, &liste); st != http.StatusOK || len(liste) != 1 {
		t.Fatalf("recherche : %d %v", st, liste)
	}
	var journal []map[string]any
	envoyerJSON(t, dir, "GET", srv.URL+"/api/journal", nil, &journal)
	n := 0
	for _, l := range journal {
		if l["action"] == "import_medicosoft" {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("journal : %d reprises notées", n)
	}
}
