// Commande kassmedical : le serveur kassMedical+, en un seul exécutable.
//
// Lancé sans option, il range ses données dans le dossier « donnees » à
// côté de l'exécutable, écoute sur le port 8080 et ouvre le navigateur.
package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/clinique"
	"github.com/christiankass/kassmedical-plus/internal/miseajour"
	"github.com/christiankass/kassmedical-plus/internal/plateforme"
	"github.com/christiankass/kassmedical-plus/internal/serveur"
	"github.com/christiankass/kassmedical-plus/internal/synchro"
)

func main() {
	port := flag.Int("port", 8080, "port d'écoute")
	donnees := flag.String("donnees", "", "dossier des données (par défaut : « donnees » à côté de l'exécutable)")
	navigateur := flag.Bool("navigateur", true, "ouvrir le navigateur au démarrage")
	majAuto := flag.Bool("mise-a-jour", true, "chercher et installer les nouvelles versions")
	enLigne := flag.Bool("en-ligne", false, "serveur en ligne de kassMedical+ : reçoit la copie des données des cliniques")
	flag.Parse()
	preparerConsole()

	exe, err := os.Executable()
	if err != nil {
		arreter(err)
	}
	if *donnees == "" {
		*donnees = filepath.Join(filepath.Dir(exe), "donnees")
	}

	// Au démarrage, personne n'est encore connecté : c'est le meilleur
	// moment pour installer une nouvelle version.
	maj := miseajour.Nouveau()
	miseajour.Nettoyer(exe)
	if maj.Active() && *majAuto {
		fmt.Printf("kassMedical+ version n° %d. Recherche d'une mise à jour…\n", maj.Actuelle)
		if installerAuDemarrage(maj, exe, *donnees) {
			relancer(exe)
			return
		}
	} else if !maj.Active() {
		*majAuto = false
	}

	registre, err := clinique.NouveauRegistre(*donnees)
	if err != nil {
		arreter(err)
	}
	if !*enLigne {
		// Chaque changement est noté pour partir vers le serveur en ligne.
		registre.Preparer = synchro.Preparer
	}
	defer registre.Fermer()

	plat, err := plateforme.Ouvrir(*donnees)
	if err != nil {
		arreter(err)
	}
	defer plat.Fermer()
	plat.Annoncer = func(code string) {
		fmt.Println()
		fmt.Println("==================================================")
		fmt.Println("  Première installation de kassMedical+")
		fmt.Println("  Code d'installation : " + code)
		fmt.Println("  Il vous sera demandé dans le navigateur pour")
		fmt.Println("  créer le compte administrateur kassMedical+.")
		fmt.Println("==================================================")
		fmt.Println()
	}
	if err := plat.PreparerInstallation(); err != nil {
		arreter(err)
	}

	adresse := fmt.Sprintf(":%d", *port)
	url := fmt.Sprintf("http://localhost:%d", *port)
	if *enLigne {
		// Une autre adresse que celle du serveur de la clinique : sur un même
		// ordinateur d'essai, les deux connexions ne se mélangent pas.
		url = fmt.Sprintf("http://127.0.0.1:%d", *port)
	}
	app := &serveur.Serveur{Cliniques: registre, Plateforme: plat, EnLigne: *enLigne}
	srv := &http.Server{
		Addr:              adresse,
		Handler:           app.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	if *majAuto {
		app.MiseAJour, app.Exe = maj, exe
		// Après une installation demandée depuis l'écran : on arrête
		// proprement, on sauvegarde les bases, puis on relance.
		app.Redemarrer = func(numero int) {
			fmt.Printf("Installation de la version n° %d : redémarrage…\n", numero)
			ctx, annuler := context.WithTimeout(context.Background(), 10*time.Second)
			defer annuler()
			srv.Shutdown(ctx)
			registre.Fermer()
			plat.Fermer()
			if err := miseajour.Sauvegarder(*donnees, numero); err != nil {
				fmt.Println("Attention : sauvegarde impossible : " + err.Error())
			}
			relancer(exe)
			os.Exit(0)
		}
		go maj.Surveiller(context.Background())
	}
	if *enLigne {
		fmt.Println("Serveur en ligne : il reçoit la copie des données des cliniques.")
	} else {
		go app.SynchroniserEnBoucle(context.Background())
	}
	fmt.Println("kassMedical+ est démarré. Ouvrez " + url + " dans votre navigateur.")
	fmt.Println("Données : " + *donnees)
	fmt.Println("Pour arrêter : fermez cette fenêtre ou appuyez sur Ctrl+C.")
	if *navigateur {
		go ouvrirNavigateur(url)
	}
	if err := srv.ListenAndServe(); err != http.ErrServerClosed {
		arreter(err)
	}
	select {} // arrêt pour mise à jour : Redemarrer termine le programme
}

// installerAuDemarrage installe la nouvelle version s'il y en a une, et
// dit s'il faut relancer le programme. Sans internet, on démarre comme
// d'habitude.
func installerAuDemarrage(maj *miseajour.Gestionnaire, exe, donnees string) bool {
	ctx, annuler := context.WithTimeout(context.Background(), 15*time.Second)
	f, err := maj.Verifier(ctx)
	annuler()
	if err != nil {
		fmt.Println("Pas de vérification possible (" + err.Error() + ").")
		return false
	}
	if f == nil {
		fmt.Println("kassMedical+ est à jour.")
		return false
	}
	fmt.Printf("Nouvelle version n° %d trouvée. Téléchargement…\n", f.Numero)
	ctx, annuler = context.WithTimeout(context.Background(), 15*time.Minute)
	defer annuler()
	if _, err := maj.Installer(ctx, exe); err != nil {
		fmt.Println("La mise à jour a échoué (" + err.Error() + "). On garde la version actuelle.")
		return false
	}
	if err := miseajour.Sauvegarder(donnees, f.Numero); err != nil {
		fmt.Println("Attention : sauvegarde impossible : " + err.Error())
	}
	fmt.Println("Mise à jour installée. Redémarrage…")
	return true
}

// arreter affiche l'erreur et attend que l'utilisateur appuie sur Entrée,
// pour que la fenêtre ne se ferme pas avant qu'il ait pu lire le message.
func arreter(err error) {
	fmt.Println("Erreur : " + err.Error())
	fmt.Println("Appuyez sur Entrée pour fermer.")
	bufio.NewReader(os.Stdin).ReadString('\n')
	os.Exit(1)
}

func ouvrirNavigateur(url string) {
	time.Sleep(500 * time.Millisecond)
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}

// argumentsRelance reprend les options du lancement, sans rouvrir le
// navigateur : la page déjà ouverte se recharge toute seule.
func argumentsRelance() []string {
	args := []string{}
	for _, a := range os.Args[1:] {
		if !strings.Contains(a, "navigateur") {
			args = append(args, a)
		}
	}
	return append(args, "-navigateur=false")
}

func dossierDe(exe string) string { return filepath.Dir(exe) }
