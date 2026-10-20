// Package demo crée une clinique de démonstration avec un compte par rôle.
//
// Depuis l'étape 2, le serveur ne la crée plus tout seul : les vraies
// cliniques sont créées par l'administrateur kassMedical+. Elle sert aux
// tests automatiques.
package demo

import (
	"fmt"

	"github.com/christiankass/kassmedical-plus/internal/audit"
	"github.com/christiankass/kassmedical-plus/internal/auth"
	"github.com/christiankass/kassmedical-plus/internal/clinique"
	"github.com/christiankass/kassmedical-plus/internal/roles"
)

const (
	Code       = "demo"
	Nom        = "Clinique de démonstration"
	MotDePasse = "demo2026"
)

// Comptes liste les comptes de démonstration (identifiant, nom, rôle).
var Comptes = []struct {
	Identifiant string
	Nom         string
	Role        roles.Role
}{
	{"directeur", "Mme Directrice Démo", roles.Directeur},
	{"medecin", "Dr Médecin Démo", roles.Medecin},
	{"infirmier", "Infirmier Démo", roles.Infirmier},
	{"accueil", "Accueil Démo", roles.Accueil},
	{"laborantin", "Laborantin Démo", roles.Laborantin},
	{"pharmacien", "Pharmacien Démo", roles.Pharmacien},
	{"caissier", "Caissier Démo", roles.Caissier},
}

// Creer crée la clinique de démonstration et ses comptes.
func Creer(r *clinique.Registre) error {
	c, err := r.Creer(Code, Nom)
	if err != nil {
		return err
	}
	if _, err := c.DB.Exec(`UPDATE clinique SET pays = 'CD', monnaie = 'CDF', monnaie_secondaire = 'USD'`); err != nil {
		return err
	}
	for _, compte := range Comptes {
		if _, err := auth.CreerUtilisateur(c.DB, compte.Identifiant, compte.Nom, compte.Role, MotDePasse); err != nil {
			return fmt.Errorf("compte %s : %w", compte.Identifiant, err)
		}
		audit.Enregistrer(c.DB, audit.Entree{Identifiant: "systeme", Action: audit.CreationCompte,
			Cible: compte.Identifiant, Details: "compte de démonstration, rôle " + string(compte.Role)})
	}
	return nil
}
