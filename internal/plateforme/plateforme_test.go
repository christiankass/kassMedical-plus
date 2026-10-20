package plateforme

import (
	"testing"

	"github.com/christiankass/kassmedical-plus/internal/auth"
	"github.com/christiankass/kassmedical-plus/internal/roles"
)

func TestCodeInstallation(t *testing.T) {
	p, err := Ouvrir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer p.Fermer()
	var annonces []string
	p.Annoncer = func(c string) { annonces = append(annonces, c) }
	if err := p.PreparerInstallation(); err != nil {
		t.Fatal(err)
	}
	if len(annonces) != 1 || len(annonces[0]) != 7 {
		t.Fatalf("annonces = %v", annonces)
	}
	code := annonces[0]
	if p.VerifierCode("000-000") && code != "000-000" {
		t.Fatal("un faux code est accepté")
	}
	if !p.VerifierCode(code) {
		t.Fatal("le bon code est refusé")
	}
	// Trop d'essais faux : le code change.
	for i := 0; i < EssaisMax; i++ {
		p.VerifierCode("faux")
	}
	if len(annonces) != 2 || p.VerifierCode(code) && annonces[1] != code {
		t.Fatalf("le code n'a pas été renouvelé : %v", annonces)
	}
}

func TestPasDeCodeUneFoisInstallee(t *testing.T) {
	p, _ := Ouvrir(t.TempDir())
	defer p.Fermer()
	if _, err := auth.CreerUtilisateur(p.DB, "christian", "Christian", roles.Administrateur, "admin2026"); err != nil {
		t.Fatal(err)
	}
	appele := false
	p.Annoncer = func(string) { appele = true }
	p.PreparerInstallation()
	if appele || p.VerifierCode("") {
		t.Fatal("un code d'installation existe alors qu'un administrateur est déjà créé")
	}
}
