// Commande kassmedical : le serveur kassMedical+, en un seul exécutable.
//
// Lancé sans option, il range ses données dans le dossier « donnees » à
// côté de l'exécutable, écoute sur le port 8080 et ouvre le navigateur.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/clinique"
	"github.com/christiankass/kassmedical-plus/internal/demo"
	"github.com/christiankass/kassmedical-plus/internal/serveur"
)

func main() {
	port := flag.Int("port", 8080, "port d'écoute")
	donnees := flag.String("donnees", "", "dossier des données (par défaut : « donnees » à côté de l'exécutable)")
	navigateur := flag.Bool("navigateur", true, "ouvrir le navigateur au démarrage")
	flag.Parse()
	preparerConsole()

	if *donnees == "" {
		exe, err := os.Executable()
		if err != nil {
			arreter(err)
		}
		*donnees = filepath.Join(filepath.Dir(exe), "donnees")
	}

	registre, err := clinique.NouveauRegistre(*donnees)
	if err != nil {
		arreter(err)
	}
	defer registre.Fermer()

	codes, err := registre.Codes()
	if err != nil {
		arreter(err)
	}
	if len(codes) == 0 {
		// Provisoire jusqu'à l'étape 2 (création d'une vraie clinique).
		if err := demo.Creer(registre); err != nil {
			arreter(err)
		}
		fmt.Println("Clinique de démonstration créée. Comptes (mot de passe « " + demo.MotDePasse + " ») :")
		for _, c := range demo.Comptes {
			fmt.Printf("  - %s\n", c.Identifiant)
		}
	}

	adresse := fmt.Sprintf(":%d", *port)
	url := fmt.Sprintf("http://localhost:%d", *port)
	srv := &http.Server{
		Addr:              adresse,
		Handler:           (&serveur.Serveur{Cliniques: registre}).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	fmt.Println("kassMedical+ est démarré. Ouvrez " + url + " dans votre navigateur.")
	fmt.Println("Données : " + *donnees)
	fmt.Println("Pour arrêter : fermez cette fenêtre ou appuyez sur Ctrl+C.")
	if *navigateur {
		go ouvrirNavigateur(url)
	}
	arreter(srv.ListenAndServe())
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
