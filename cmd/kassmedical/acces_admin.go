package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/christiankass/kassmedical-plus/internal/audit"
	"github.com/christiankass/kassmedical-plus/internal/auth"
	"github.com/christiankass/kassmedical-plus/internal/plateforme"
)

// changerMotDePasseAdmin redonne l'accès à l'espace administrateur quand le
// mot de passe est perdu. Il se lance sur l'ordinateur serveur lui-même
// (option -mot-de-passe-admin) : y avoir accès prouve qu'on en est responsable.
func changerMotDePasseAdmin(dossier string, entree io.Reader, sortie io.Writer) error {
	if _, err := os.Stat(filepath.Join(dossier, "plateforme.db")); err != nil {
		return fmt.Errorf("aucune installation de kassMedical+ dans %s", dossier)
	}
	plat, err := plateforme.Ouvrir(dossier)
	if err != nil {
		return err
	}
	defer plat.Fermer()

	type compte struct {
		id               int64
		identifiant, nom string
	}
	var comptes []compte
	lignes, err := plat.DB.Query(`SELECT id, identifiant, nom_complet FROM utilisateurs WHERE actif = 1 ORDER BY id`)
	if err != nil {
		return err
	}
	for lignes.Next() {
		var c compte
		if err := lignes.Scan(&c.id, &c.identifiant, &c.nom); err != nil {
			lignes.Close()
			return err
		}
		comptes = append(comptes, c)
	}
	lignes.Close()
	if len(comptes) == 0 {
		return errors.New("aucun compte administrateur : ouvrez kassMedical+ dans le navigateur pour le créer")
	}

	lecteur := bufio.NewReader(entree)
	lire := func(question string) string {
		fmt.Fprint(sortie, question)
		ligne, _ := lecteur.ReadString('\n')
		return strings.TrimSpace(ligne)
	}

	fmt.Fprintln(sortie, "Comptes administrateurs kassMedical+ :")
	for _, c := range comptes {
		fmt.Fprintf(sortie, "  - identifiant « %s » (%s)\n", c.identifiant, c.nom)
	}
	choisi := comptes[0]
	if len(comptes) > 1 {
		saisi := lire("Identifiant du compte à débloquer : ")
		trouve := false
		for _, c := range comptes {
			if strings.EqualFold(c.identifiant, saisi) {
				choisi, trouve = c, true
			}
		}
		if !trouve {
			return fmt.Errorf("aucun compte « %s »", saisi)
		}
	}

	for {
		mdp := lire(fmt.Sprintf("Nouveau mot de passe pour « %s » : ", choisi.identifiant))
		if err := auth.VerifierMotDePasse(mdp); err != nil {
			fmt.Fprintln(sortie, "  "+err.Error())
			continue
		}
		if lire("Retapez-le : ") != mdp {
			fmt.Fprintln(sortie, "  Les deux saisies sont différentes, recommencez.")
			continue
		}
		if err := auth.ChangerMotDePasse(plat.DB, choisi.id, mdp); err != nil {
			return err
		}
		break
	}
	// Un téléphone perdu ou changé est aussi un accès perdu : la double
	// vérification repart de zéro, et le compte est débloqué.
	if err := plat.OublierDeuxFacteurs(choisi.id); err != nil {
		return err
	}
	if _, err := plat.DB.Exec(`UPDATE utilisateurs SET echecs_code = 0, echecs_connexion = 0, bloque_jusqua = NULL WHERE id = ?`, choisi.id); err != nil {
		return err
	}
	audit.Enregistrer(plat.DB, audit.Entree{Identifiant: "systeme", Action: audit.ChangementMotDePasse,
		Cible: choisi.identifiant, Details: "mot de passe changé et double vérification remise à zéro sur l'ordinateur serveur (accès perdu)"})
	fmt.Fprintf(sortie, "\nC'est fait. Connectez-vous avec l'identifiant « %s » et ce nouveau mot de passe.\n", choisi.identifiant)
	fmt.Fprintln(sortie, "La double vérification est remise à zéro : à la connexion, photographiez le nouveau code QR avec l'appli de votre téléphone.")
	return nil
}
