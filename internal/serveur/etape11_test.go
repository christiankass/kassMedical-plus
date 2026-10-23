package serveur

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/christiankass/kassmedical-plus/internal/certificat"
	"github.com/christiankass/kassmedical-plus/internal/clinique"
	"github.com/christiankass/kassmedical-plus/internal/plateforme"
	"github.com/christiankass/kassmedical-plus/internal/synchro"
)

// serveurEnLigneHTTPS démarre un serveur en ligne en HTTPS avec son
// certificat fait maison, comme sur le VPS sans nom de domaine.
func serveurEnLigneHTTPS(t *testing.T) (*httptest.Server, *http.Client, string) {
	t.Helper()
	dossier := t.TempDir()
	reg, err := clinique.NouveauRegistre(dossier)
	if err != nil {
		t.Fatal(err)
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
	cert, empreinte, err := certificat.Maison(dossier)
	if err != nil {
		t.Fatal(err)
	}
	s := &Serveur{Cliniques: reg, Plateforme: plat, EnLigne: true, EmpreinteCertificat: empreinte}
	srv := httptest.NewUnstartedServer(s.Handler())
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{cert}}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	// Le navigateur de l'administrateur a accepté l'avertissement.
	admin := nouveauClient()
	admin.Transport = &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}
	envoyerJSON(t, admin, "POST", srv.URL+"/api/installation", map[string]string{
		"code": code, "identifiant": "christian", "nomComplet": "Christian K", "motDePasse": "admin2026"}, nil)
	return srv, admin, empreinte
}

func TestLiaisonAvecCertificatMaison(t *testing.T) {
	_, srvLocal, adminLocal := serveurDeTest(t, false)
	creerCliniqueTest(t, srvLocal, adminLocal)
	srvEnLigne, adminEnLigne, empreinte := serveurEnLigneHTTPS(t)
	autre, _, _ := serveurEnLigneHTTPS(t)

	var ab map[string]string
	if st := envoyerJSON(t, adminEnLigne, "POST", srvEnLigne.URL+"/api/admin/abonnements",
		map[string]string{"code": "sainte-grace", "nom": "Clinique Sainte-Grâce"}, &ab); st != http.StatusCreated {
		t.Fatalf("abonnement : %d", st)
	}
	if !strings.HasSuffix(ab["cle"], "."+empreinte) {
		t.Fatalf("l'empreinte n'est pas dans la clé : %q", ab["cle"])
	}
	lier := func(adresse, cle string) synchro.Etat {
		var etat synchro.Etat
		envoyerJSON(t, adminLocal, "PUT", srvLocal.URL+"/api/admin/cliniques/sainte-grace/liaison",
			map[string]string{"adresse": adresse, "cle": cle}, &etat)
		return etat
	}
	// Un autre serveur (même adresse usurpée) n'a pas le bon certificat.
	if e := lier(autre.URL, ab["cle"]); !strings.Contains(e.DerniereErreur, "certificat attendu") {
		t.Fatalf("faux serveur accepté : %+v", e)
	}
	// Sans l'empreinte, un certificat fait maison n'est pas reconnu.
	cleSeule, _ := synchro.SeparerCle(ab["cle"])
	if e := lier(srvEnLigne.URL, cleSeule); e.DerniereErreur == "" {
		t.Fatalf("certificat inconnu accepté sans empreinte : %+v", e)
	}
	// Avec la clé complète, tout part.
	if e := lier(srvEnLigne.URL, ab["cle"]); e.DerniereErreur != "" || e.DerniereSynchro == "" {
		t.Fatalf("liaison en HTTPS : %+v", e)
	}
	// Une clé avec empreinte exige une adresse en https://.
	if st := envoyerJSON(t, adminLocal, "PUT", srvLocal.URL+"/api/admin/cliniques/sainte-grace/liaison",
		map[string]string{"adresse": strings.Replace(srvEnLigne.URL, "https", "http", 1), "cle": ab["cle"]}, nil); st != http.StatusBadRequest {
		t.Fatalf("http avec empreinte : %d", st)
	}
}
