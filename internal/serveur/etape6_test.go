package serveur

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/christiankass/kassmedical-plus/internal/clinique"
	"github.com/christiankass/kassmedical-plus/internal/plateforme"
	"github.com/christiankass/kassmedical-plus/internal/synchro"
)

// serveurDeTest démarre un serveur neuf, de clinique ou en ligne, et
// renvoie le client de son administrateur.
func serveurDeTest(t *testing.T, enLigne bool) (*Serveur, *httptest.Server, *http.Client) {
	t.Helper()
	dossier := t.TempDir()
	reg, err := clinique.NouveauRegistre(dossier)
	if err != nil {
		t.Fatal(err)
	}
	if !enLigne {
		reg.Preparer = synchro.Preparer
	}
	t.Cleanup(reg.Fermer)
	plat, err := plateforme.Ouvrir(dossier)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(plat.Fermer)
	var code string
	plat.Annoncer = func(c string) { code = c }
	plat.PreparerInstallation()
	s := &Serveur{Cliniques: reg, Plateforme: plat, EnLigne: enLigne}
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(srv.Close)
	return s, srv, installer(t, srv, code)
}

func TestSynchronisationEnLigne(t *testing.T) {
	local, srvLocal, adminLocal := serveurDeTest(t, false)
	_, srvEnLigne, adminEnLigne := serveurDeTest(t, true)
	creerCliniqueTest(t, srvLocal, adminLocal)

	// Sur le serveur en ligne, on ne crée pas de clinique : on crée un
	// abonnement, qui donne la clé de liaison.
	if st := envoyerJSON(t, adminEnLigne, "POST", srvEnLigne.URL+"/api/admin/cliniques", map[string]any{"code": "x"}, nil); st != http.StatusBadRequest {
		t.Fatalf("création de clinique en ligne : %d", st)
	}
	var ab map[string]string
	if st := envoyerJSON(t, adminEnLigne, "POST", srvEnLigne.URL+"/api/admin/abonnements",
		map[string]string{"code": "sainte-grace", "nom": "Clinique Sainte-Grâce"}, &ab); st != http.StatusCreated {
		t.Fatalf("abonnement : %d", st)
	}

	// Une fausse clé est refusée.
	var etat synchro.Etat
	envoyerJSON(t, adminLocal, "PUT", srvLocal.URL+"/api/admin/cliniques/sainte-grace/liaison",
		map[string]string{"adresse": srvEnLigne.URL, "cle": "sainte-grace.fauxfauxfauxfauxfauxfaux"}, &etat)
	if etat.DerniereErreur == "" {
		t.Fatalf("fausse clé acceptée : %+v", etat)
	}
	if st := envoyerJSON(t, adminLocal, "PUT", srvLocal.URL+"/api/admin/cliniques/sainte-grace/liaison",
		map[string]string{"adresse": srvEnLigne.URL, "cle": ab["cle"]}, &etat); st != http.StatusOK {
		t.Fatalf("liaison : %d", st)
	}
	if etat.DerniereErreur != "" || etat.EnAttente != 0 || etat.DerniereSynchro == "" {
		t.Fatalf("après le premier envoi : %+v", etat)
	}

	// Le directeur travaille ; les données arrivent en ligne.
	directeur := nouveauClient()
	if r := connecter(t, directeur, srvLocal.URL, "sainte-grace", "directeur", "direction2026"); r.StatusCode != http.StatusOK {
		t.Fatalf("connexion du directeur : %d", r.StatusCode)
	}
	var etatDir synchro.Etat
	envoyerJSON(t, directeur, "GET", srvLocal.URL+"/api/synchro", nil, &etatDir)
	if !etatDir.Liee {
		t.Fatalf("état vu du directeur : %+v", etatDir)
	}
	local.Synchroniser(context.Background())
	var fiches []FicheAbonnement
	envoyerJSON(t, adminEnLigne, "GET", srvEnLigne.URL+"/api/admin/abonnements", nil, &fiches)
	if len(fiches) != 1 || fiches[0].Utilisation == nil || fiches[0].Utilisation.Comptes != 1 || fiches[0].LignesRecues == 0 {
		t.Fatalf("abonnements : %+v", fiches)
	}

	// Personne ne travaille sur la copie en ligne.
	if st := envoyerJSON(t, nouveauClient(), "POST", srvEnLigne.URL+"/api/connexion", map[string]string{
		"clinique": "sainte-grace", "identifiant": "directeur", "motDePasse": "direction2026"}, nil); st != http.StatusForbidden {
		t.Fatalf("connexion sur la copie en ligne : %d", st)
	}

	// Suspension : appliquée au prochain envoi.
	if st := envoyerJSON(t, adminEnLigne, "POST", srvEnLigne.URL+"/api/admin/abonnements/sainte-grace/suspension",
		map[string]any{"suspendue": true}, nil); st != http.StatusBadRequest {
		t.Fatalf("suspension sans motif : %d", st)
	}
	envoyerJSON(t, adminEnLigne, "POST", srvEnLigne.URL+"/api/admin/abonnements/sainte-grace/suspension",
		map[string]any{"suspendue": true, "motif": "abonnement impayé"}, nil)
	local.Synchroniser(context.Background())
	if s := statut(t, directeur, srvLocal.URL+"/api/moi"); s != http.StatusForbidden {
		t.Fatalf("clinique suspendue : %d", s)
	}
	envoyerJSON(t, adminEnLigne, "POST", srvEnLigne.URL+"/api/admin/abonnements/sainte-grace/suspension",
		map[string]any{"suspendue": false}, nil)
	local.Synchroniser(context.Background())
	if s := statut(t, directeur, srvLocal.URL+"/api/moi"); s != http.StatusOK {
		t.Fatalf("clinique réactivée : %d", s)
	}

	// Nouvelle clé : l'ancienne ne marche plus.
	envoyerJSON(t, adminEnLigne, "POST", srvEnLigne.URL+"/api/admin/abonnements/sainte-grace/cle", nil, nil)
	envoyerJSON(t, adminLocal, "POST", srvLocal.URL+"/api/admin/cliniques/sainte-grace/liaison/envoi", nil, &etat)
	if etat.DerniereErreur == "" {
		t.Fatalf("ancienne clé acceptée : %+v", etat)
	}
}
