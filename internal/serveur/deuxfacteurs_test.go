package serveur

import (
	"net/http"
	"testing"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/totp"
)

// La connexion à l'espace administrateur demande, après le mot de passe,
// le code à 6 chiffres de l'appli du téléphone. La première fois, la page
// donne le code QR à photographier.
func TestDoubleVerificationAdmin(t *testing.T) {
	srv, _, code := plateformeDeTest(t)
	installer(t, srv, code)
	identifiants := map[string]string{"identifiant": "christian", "motDePasse": "admin2026"}

	type etape struct {
		Etape struct {
			Jeton      string `json:"jeton"`
			Configurer bool   `json:"configurer"`
			Secret     string `json:"secret"`
			Lien       string `json:"lien"`
		} `json:"etape"`
	}

	// Le mot de passe seul n'ouvre pas de session.
	c := nouveauClient()
	var e etape
	if st := envoyerJSON(t, c, "POST", srv.URL+"/api/admin/connexion", identifiants, &e); st != http.StatusOK {
		t.Fatalf("mot de passe : statut %d", st)
	}
	if !e.Etape.Configurer || e.Etape.Secret == "" || e.Etape.Lien == "" || e.Etape.Jeton == "" {
		t.Fatalf("première connexion sans code QR : %+v", e)
	}
	if s := statut(t, c, srv.URL+"/api/admin/moi"); s != http.StatusUnauthorized {
		t.Fatalf("session ouverte avant le code : %d", s)
	}
	secret := e.Etape.Secret

	// Code faux puis bon : la session s'ouvre et l'appli est enregistrée.
	if st := envoyerJSON(t, c, "POST", srv.URL+"/api/admin/connexion/code", map[string]string{"jeton": e.Etape.Jeton, "code": "000000"}, nil); st != http.StatusUnauthorized {
		t.Fatalf("code faux : statut %d", st)
	}
	bon, _ := totp.Code(secret, time.Now())
	if st := envoyerJSON(t, c, "POST", srv.URL+"/api/admin/connexion/code", map[string]string{"jeton": e.Etape.Jeton, "code": bon}, nil); st != http.StatusOK {
		t.Fatalf("bon code : statut %d", st)
	}
	if s := statut(t, c, srv.URL+"/api/admin/moi"); s != http.StatusOK {
		t.Fatalf("session après le code : %d", s)
	}
	// Le jeton ne sert qu'une fois.
	if st := envoyerJSON(t, nouveauClient(), "POST", srv.URL+"/api/admin/connexion/code", map[string]string{"jeton": e.Etape.Jeton, "code": bon}, nil); st != http.StatusUnauthorized {
		t.Fatalf("jeton réutilisé : statut %d", st)
	}

	// Connexion suivante : plus de code QR, et le code déjà utilisé est refusé.
	c2 := nouveauClient()
	e = etape{}
	envoyerJSON(t, c2, "POST", srv.URL+"/api/admin/connexion", identifiants, &e)
	if e.Etape.Configurer || e.Etape.Secret != "" {
		t.Fatalf("code QR redonné : %+v", e)
	}
	if st := envoyerJSON(t, c2, "POST", srv.URL+"/api/admin/connexion/code", map[string]string{"jeton": e.Etape.Jeton, "code": bon}, nil); st != http.StatusUnauthorized {
		t.Fatalf("même code deux fois : statut %d", st)
	}

	// Cinq codes faux : le compte est bloqué, même avec le bon mot de passe.
	for i := 0; i < 3; i++ {
		envoyerJSON(t, c2, "POST", srv.URL+"/api/admin/connexion/code", map[string]string{"jeton": e.Etape.Jeton, "code": "111111"}, nil)
	}
	if st := envoyerJSON(t, c2, "POST", srv.URL+"/api/admin/connexion/code", map[string]string{"jeton": e.Etape.Jeton, "code": "111111"}, nil); st != http.StatusTooManyRequests {
		t.Fatalf("5e code faux : statut %d", st)
	}
	if st := envoyerJSON(t, nouveauClient(), "POST", srv.URL+"/api/admin/connexion", identifiants, nil); st != http.StatusTooManyRequests {
		t.Fatalf("mot de passe pendant le blocage : statut %d", st)
	}
}
