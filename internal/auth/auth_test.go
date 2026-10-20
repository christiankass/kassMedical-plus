package auth

import (
	"errors"
	"testing"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/clinique"
	"github.com/christiankass/kassmedical-plus/internal/roles"
)

func TestVerifierMotDePasse(t *testing.T) {
	for mdp, ok := range map[string]bool{"court1": false, "sanschiffre": false, "demo2026": true} {
		if err := VerifierMotDePasse(mdp); (err == nil) != ok {
			t.Errorf("%q : err = %v", mdp, err)
		}
	}
}

func TestSessionExpireApresInactivite(t *testing.T) {
	reg, err := clinique.NouveauRegistre(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Fermer()
	c, err := reg.Creer("test", "Test")
	if err != nil {
		t.Fatal(err)
	}
	id, err := CreerUtilisateur(c.DB, "medecin", "Dr Test", roles.Medecin, "test2026")
	if err != nil {
		t.Fatal(err)
	}
	jeton, err := OuvrirSession(c.DB, id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Session(c.DB, jeton); err != nil {
		t.Fatalf("session neuve refusée : %v", err)
	}
	vieux := time.Now().Add(-Inactivite - time.Minute).UTC().Format(time.RFC3339)
	if _, err := c.DB.Exec(`UPDATE sessions SET derniere_activite = ?`, vieux); err != nil {
		t.Fatal(err)
	}
	if _, err := Session(c.DB, jeton); !errors.Is(err, ErrSessionExpiree) {
		t.Fatalf("err = %v, attendu ErrSessionExpiree", err)
	}
	if _, err := Session(c.DB, jeton); !errors.Is(err, ErrSession) {
		t.Fatalf("la session expirée n'a pas été supprimée : %v", err)
	}
}

func TestMotDePasseNonStockeEnClair(t *testing.T) {
	reg, _ := clinique.NouveauRegistre(t.TempDir())
	defer reg.Fermer()
	c, _ := reg.Creer("test", "Test")
	if _, err := CreerUtilisateur(c.DB, "a", "A", roles.Caissier, "secret2026"); err != nil {
		t.Fatal(err)
	}
	var hash string
	c.DB.QueryRow(`SELECT mot_de_passe_hash FROM utilisateurs`).Scan(&hash)
	if hash == "secret2026" || len(hash) < 50 {
		t.Fatalf("mot de passe mal protégé : %q", hash)
	}
}
