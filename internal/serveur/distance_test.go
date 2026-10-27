package serveur

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/totp"
)

// TestAccesDistanceDirecteur : le directeur consulte la copie en ligne,
// avec le code de son téléphone, sans pouvoir rien y modifier.
func TestAccesDistanceDirecteur(t *testing.T) {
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
		"identifiant": "caisse1", "nomComplet": "B. Kalala", "role": "caissier", "motDePasse": "caisse2026"}, nil)
	local.Synchroniser(context.Background())

	type etape struct {
		Etape struct {
			Jeton      string `json:"jeton"`
			Configurer bool   `json:"configurer"`
			Secret     string `json:"secret"`
		} `json:"etape"`
	}
	directeur := map[string]string{"clinique": "sg2026", "identifiant": "directeur", "motDePasse": "direction2026"}

	// Tant que la clinique ne l'a pas autorisé, personne n'entre.
	if st := envoyerJSON(t, nouveauClient(), "POST", srvEnLigne.URL+"/api/connexion", directeur, nil); st != http.StatusForbidden {
		t.Fatalf("accès non autorisé : %d", st)
	}

	// Le directeur l'autorise sur le serveur de la clinique.
	if st := envoyerJSON(t, dir, "PUT", srvLocal.URL+"/api/parametres/acces-distance", map[string]bool{"autorise": true}, nil); st != http.StatusNoContent {
		t.Fatalf("autorisation : %d", st)
	}
	local.Synchroniser(context.Background())

	// Les autres comptes restent refusés, même avec le bon mot de passe.
	if st := envoyerJSON(t, nouveauClient(), "POST", srvEnLigne.URL+"/api/connexion",
		map[string]string{"clinique": "sg2026", "identifiant": "caisse1", "motDePasse": "caisse2026"}, nil); st != http.StatusForbidden {
		t.Fatalf("caissier à distance : %d", st)
	}

	// Mot de passe juste : il faut encore le code du téléphone.
	c := nouveauClient()
	var e etape
	if st := envoyerJSON(t, c, "POST", srvEnLigne.URL+"/api/connexion", directeur, &e); st != http.StatusOK {
		t.Fatalf("mot de passe du directeur : %d", st)
	}
	if !e.Etape.Configurer || e.Etape.Secret == "" {
		t.Fatalf("première connexion sans code QR : %+v", e)
	}
	if s := statut(t, c, srvEnLigne.URL+"/api/moi"); s != http.StatusUnauthorized {
		t.Fatalf("session ouverte avant le code : %d", s)
	}
	bon, _ := totp.Code(e.Etape.Secret, time.Now())
	var moi struct {
		Distance *struct {
			CopieDu string `json:"copieDu"`
		} `json:"distance"`
	}
	if st := envoyerJSON(t, c, "POST", srvEnLigne.URL+"/api/connexion/code", map[string]string{"jeton": e.Etape.Jeton, "code": bon}, &moi); st != http.StatusOK {
		t.Fatalf("bon code : %d", st)
	}
	if moi.Distance == nil || moi.Distance.CopieDu == "" {
		t.Fatalf("date de la copie absente : %+v", moi)
	}

	// Lecture : oui. Écriture : non, et la copie n'a pas bougé.
	for _, u := range []string{"/api/moi", "/api/statistiques", "/api/caisse", "/api/parametres", "/api/journal"} {
		if s := statut(t, c, srvEnLigne.URL+u); s != http.StatusOK {
			t.Fatalf("lecture %s : %d", u, s)
		}
	}
	if st := envoyerJSON(t, c, "PUT", srvEnLigne.URL+"/api/parametres/caisse", map[string]int{"remiseMax": 50}, nil); st != http.StatusForbidden {
		t.Fatalf("écriture à distance : %d", st)
	}
	var p struct {
		Clinique struct {
			RemiseMax int `json:"remiseMax"`
		} `json:"clinique"`
	}
	envoyerJSON(t, c, "GET", srvEnLigne.URL+"/api/parametres", nil, &p)
	if p.Clinique.RemiseMax == 50 {
		t.Fatal("la copie en ligne a été modifiée")
	}
	// Le journal de la copie ne reçoit rien ; celui de kassMedical+ garde la trace.
	var journal []struct {
		Identifiant string `json:"identifiant"`
		Action      string `json:"action"`
	}
	envoyerJSON(t, adminEnLigne, "GET", srvEnLigne.URL+"/api/admin/journal", nil, &journal)
	trouve := false
	for _, j := range journal {
		if j.Identifiant == "directeur (sg2026)" && j.Action == "connexion" {
			trouve = true
		}
	}
	if !trouve {
		t.Fatalf("connexion à distance absente du journal de kassMedical+ : %+v", journal)
	}

	// Une nouvelle connexion ne redonne pas le code QR.
	c2 := nouveauClient()
	e = etape{}
	envoyerJSON(t, c2, "POST", srvEnLigne.URL+"/api/connexion", directeur, &e)
	if e.Etape.Configurer || e.Etape.Secret != "" {
		t.Fatalf("code QR redonné : %+v", e)
	}
	// Un jeton du directeur n'ouvre pas l'espace administrateur.
	if st := envoyerJSON(t, nouveauClient(), "POST", srvEnLigne.URL+"/api/admin/connexion/code",
		map[string]string{"jeton": e.Etape.Jeton, "code": bon}, nil); st != http.StatusUnauthorized {
		t.Fatalf("jeton du directeur dans l'espace admin : %d", st)
	}

	// Cinq mots de passe faux : bloqué, même avec le bon mot de passe.
	faux := map[string]string{"clinique": "sg2026", "identifiant": "directeur", "motDePasse": "pas-le-bon"}
	for i := 0; i < 4; i++ {
		envoyerJSON(t, nouveauClient(), "POST", srvEnLigne.URL+"/api/connexion", faux, nil)
	}
	if st := envoyerJSON(t, nouveauClient(), "POST", srvEnLigne.URL+"/api/connexion", faux, nil); st != http.StatusTooManyRequests {
		t.Fatalf("cinquième essai faux : %d", st)
	}
	if st := envoyerJSON(t, nouveauClient(), "POST", srvEnLigne.URL+"/api/connexion", directeur, nil); st != http.StatusTooManyRequests {
		t.Fatalf("bon mot de passe pendant le blocage : %d", st)
	}
	// Le blocage reste en ligne : le directeur travaille toujours dans sa clinique.
	if r := connecter(t, nouveauClient(), srvLocal.URL, "sg2026", "directeur", "direction2026"); r.StatusCode != http.StatusOK {
		t.Fatalf("connexion locale après blocage en ligne : %d", r.StatusCode)
	}

	// La clinique ferme l'accès : la session à distance s'arrête au prochain envoi.
	envoyerJSON(t, dir, "PUT", srvLocal.URL+"/api/parametres/acces-distance", map[string]bool{"autorise": false}, nil)
	local.Synchroniser(context.Background())
	if s := statut(t, c, srvEnLigne.URL+"/api/moi"); s != http.StatusForbidden {
		t.Fatalf("session après fermeture de l'accès : %d", s)
	}
}
