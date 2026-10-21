package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/christiankass/kassmedical-plus/internal/auth"
	"github.com/christiankass/kassmedical-plus/internal/plateforme"
	"github.com/christiankass/kassmedical-plus/internal/roles"
)

func TestChangerMotDePasseAdmin(t *testing.T) {
	dossier := t.TempDir()
	plat, err := plateforme.Ouvrir(dossier)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := auth.CreerUtilisateur(plat.DB, "christian", "Christian K", roles.Administrateur, "ancien2026"); err != nil {
		t.Fatal(err)
	}
	plat.Fermer()

	// Un mot de passe trop court, deux saisies différentes, puis le bon.
	var sortie bytes.Buffer
	saisies := "court\nnouveau2026\nautre2026\nnouveau2026\nnouveau2026\n"
	if err := changerMotDePasseAdmin(dossier, strings.NewReader(saisies), &sortie); err != nil {
		t.Fatalf("%v\n%s", err, sortie.String())
	}
	for _, attendu := range []string{"« christian »", "différentes", "C'est fait"} {
		if !strings.Contains(sortie.String(), attendu) {
			t.Errorf("la sortie ne contient pas %q :\n%s", attendu, sortie.String())
		}
	}

	plat, _ = plateforme.Ouvrir(dossier)
	defer plat.Fermer()
	if _, err := auth.Authentifier(plat.DB, "christian", "nouveau2026"); err != nil {
		t.Errorf("le nouveau mot de passe ne marche pas : %v", err)
	}
	if _, err := auth.Authentifier(plat.DB, "christian", "ancien2026"); err == nil {
		t.Error("l'ancien mot de passe marche encore")
	}
}

func TestChangerMotDePasseAdminSansInstallation(t *testing.T) {
	if err := changerMotDePasseAdmin(t.TempDir(), strings.NewReader(""), &bytes.Buffer{}); err == nil {
		t.Error("une erreur était attendue sans plateforme.db")
	}
}
