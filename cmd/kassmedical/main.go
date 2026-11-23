// Commande kassmedical : le serveur kassMedical+, en un seul exécutable.
//
// Sous Windows, un double-clic l'installe comme service Windows (il
// tourne alors sans fenêtre et démarre avec l'ordinateur), ou ouvre
// l'application s'il est déjà installé.
//
// Avec des options (par exemple -port), il tourne dans une fenêtre de
// commande, comme pendant les essais : ses données sont alors dans le
// dossier « donnees » à côté de l'exécutable.
package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/certificat"
	"github.com/christiankass/kassmedical-plus/internal/clinique"
	"github.com/christiankass/kassmedical-plus/internal/coffre"
	"github.com/christiankass/kassmedical-plus/internal/miseajour"
	"github.com/christiankass/kassmedical-plus/internal/patients"
	"github.com/christiankass/kassmedical-plus/internal/plateforme"
	"github.com/christiankass/kassmedical-plus/internal/relais"
	"github.com/christiankass/kassmedical-plus/internal/sauvegarde"
	"github.com/christiankass/kassmedical-plus/internal/serveur"
	"github.com/christiankass/kassmedical-plus/internal/synchro"
)

// options regroupe les options de la ligne de commande.
type options struct {
	port         int
	donnees      string
	navigateur   bool
	majAuto      bool
	enLigne      bool
	portAppels   int    // relais des appels de téléconsultation (serveur en ligne)
	adressePub   string // adresse IP publique du serveur en ligne, pour le relais
	https        bool
	certificat   string
	cleCert      string
	installer    bool
	installerEL  bool
	desinstalEL  bool
	desinstaller bool
	motDePasse   bool
	fenetre      bool
	admin        bool // avec -fenetre : ouvrir l'espace administrateur
	restaurer    string
	cle          string // clé des sauvegardes donnée pour -restaurer
	voirCle      bool
	portDonne    bool // -port est dans la ligne de commande
	nombre       int  // nombre d'options données
}

// enService est vrai quand le programme tourne comme service Windows.
var enService bool

func main() {
	o := &options{}
	flag.IntVar(&o.port, "port", 8080, "port d'écoute")
	flag.StringVar(&o.donnees, "donnees", "", "dossier des données (par défaut : « donnees » à côté de l'exécutable)")
	flag.BoolVar(&o.navigateur, "navigateur", true, "ouvrir le navigateur au démarrage")
	flag.BoolVar(&o.majAuto, "mise-a-jour", true, "chercher et installer les nouvelles versions")
	flag.BoolVar(&o.enLigne, "en-ligne", false, "serveur en ligne de kassMedical+ : reçoit la copie des données des cliniques")
	flag.IntVar(&o.portAppels, "port-appels", 3478, "serveur en ligne : port du relais des appels de téléconsultation (UDP et TCP)")
	flag.StringVar(&o.adressePub, "adresse-publique", "", "serveur en ligne : adresse IP publique, pour le relais des appels (trouvée seule d'habitude)")
	flag.BoolVar(&o.https, "https", false, "HTTPS (serveur en ligne) : certificat fait maison, ou celui de -certificat")
	flag.StringVar(&o.certificat, "certificat", "", "fichier .pem du certificat HTTPS (nom de domaine)")
	flag.StringVar(&o.cleCert, "cle-certificat", "", "fichier .pem de la clé privée du certificat HTTPS")
	flag.BoolVar(&o.installer, "installer", false, "installer kassMedical+ comme service Windows")
	flag.BoolVar(&o.installerEL, "installer-en-ligne", false, "installer le serveur en ligne de kassMedical+ comme service Windows (avec -port)")
	flag.BoolVar(&o.desinstalEL, "desinstaller-en-ligne", false, "retirer le service du serveur en ligne (les données sont gardées)")
	flag.BoolVar(&o.desinstaller, "desinstaller", false, "retirer le service Windows (les données sont gardées)")
	flag.BoolVar(&o.motDePasse, "mot-de-passe-admin", false, "choisir un nouveau mot de passe administrateur kassMedical+ (accès perdu)")
	flag.BoolVar(&o.fenetre, "fenetre", false, "ouvrir kassMedical+ dans sa propre fenêtre (raccourci du bureau)")
	flag.BoolVar(&o.admin, "admin", false, "avec -fenetre : ouvrir l'espace administrateur kassMedical+ (raccourci « kassMedical+ Administration »)")
	flag.StringVar(&o.restaurer, "restaurer", "", "revenir à une sauvegarde quotidienne (date AAAA-MM-JJ, ou « liste » pour les voir)")
	flag.StringVar(&o.cle, "cle", "", "avec -restaurer : clé de secours des sauvegardes (sauvegardes venues d'un autre ordinateur)")
	flag.BoolVar(&o.voirCle, "cle-sauvegardes", false, "afficher la clé de secours des sauvegardes, à recopier et garder en lieu sûr")
	flag.Parse()
	o.nombre = flag.NFlag()
	flag.Visit(func(f *flag.Flag) { o.portDonne = o.portDonne || f.Name == "port" })
	if lancerWindows(o) {
		return
	}
	preparerConsole()
	if o.motDePasse {
		if o.donnees == "" {
			exe, _ := os.Executable()
			o.donnees = filepath.Join(filepath.Dir(exe), "donnees")
		}
		if err := changerMotDePasseAdmin(o.donnees, os.Stdin, os.Stdout); err != nil {
			arreter(err)
		}
		return
	}
	if o.voirCle {
		if o.donnees == "" {
			exe, _ := os.Executable()
			o.donnees = filepath.Join(filepath.Dir(exe), "donnees")
		}
		if err := montrerCle(o.donnees, os.Stdout); err != nil {
			arreter(err)
		}
		return
	}
	if o.restaurer != "" {
		if o.donnees == "" {
			exe, _ := os.Executable()
			o.donnees = filepath.Join(filepath.Dir(exe), "donnees")
		}
		if o.restaurer != "liste" {
			fmt.Println("kassMedical+ doit être arrêté (sa fenêtre fermée) : les bases ne doivent pas être ouvertes.")
		}
		if err := restaurerSauvegarde(o.donnees, o.restaurer, o.cle, os.Stdout); err != nil {
			arreter(err)
		}
		return
	}
	executer(o, nil)
}

// montrerCle affiche la clé de secours des sauvegardes (créée si besoin).
func montrerCle(donnees string, sortie io.Writer) error {
	cle, err := coffre.Charger(donnees)
	if err != nil {
		return err
	}
	fmt.Fprintln(sortie, "Clé de secours des sauvegardes kassMedical+ :")
	fmt.Fprintln(sortie, "")
	fmt.Fprintln(sortie, "    "+cle.Texte())
	fmt.Fprintln(sortie, "")
	fmt.Fprintln(sortie, "Les sauvegardes sont chiffrées avec cette clé. Sans elle, personne ne peut les")
	fmt.Fprintln(sortie, "relire, pas même vous si cet ordinateur est perdu. Recopiez-la sur papier et")
	fmt.Fprintln(sortie, "gardez-la en lieu sûr, loin de cet ordinateur et du disque des sauvegardes.")
	return nil
}

// restaurerSauvegarde remet les bases d'une sauvegarde quotidienne (ou
// d'une copie avant-…). Le serveur doit être arrêté. Avec « liste », elle
// montre seulement les sauvegardes. cleTexte est la clé de secours, pour
// des sauvegardes venues d'un autre ordinateur ; vide, c'est la clé de
// cet ordinateur.
func restaurerSauvegarde(donnees, nom, cleTexte string, sortie io.Writer) error {
	liste := sauvegarde.Liste(donnees)
	montrer := func() {
		if len(liste) == 0 {
			fmt.Fprintln(sortie, "Aucune sauvegarde quotidienne dans "+sauvegarde.Dossier(donnees)+".")
		} else {
			fmt.Fprintln(sortie, "Sauvegardes disponibles (la plus récente d'abord) :")
			for _, n := range liste {
				fmt.Fprintln(sortie, "  "+strings.TrimPrefix(n, "jour-"))
			}
		}
		if autres := sauvegarde.Autres(donnees); len(autres) > 0 {
			fmt.Fprintln(sortie, "Autres copies :")
			for _, n := range autres {
				fmt.Fprintln(sortie, "  "+n)
			}
		}
	}
	if nom == "liste" {
		montrer()
		return nil
	}
	var cle coffre.Cle
	var err error
	if cleTexte != "" {
		cle, err = coffre.LireTexte(cleTexte)
	} else {
		cle, err = coffre.Charger(donnees)
	}
	if err != nil {
		return err
	}
	cote, err := sauvegarde.Restaurer(donnees, nom, cle)
	if errors.Is(err, sauvegarde.ErrInconnue) {
		montrer()
		return fmt.Errorf("pas de sauvegarde « %s »", nom)
	}
	if errors.Is(err, coffre.ErrMauvaiseCle) {
		fmt.Fprintln(sortie, "Cette sauvegarde a été chiffrée avec une autre clé, par exemple celle d'un autre")
		fmt.Fprintln(sortie, "ordinateur. Rien n'a été changé. Relancez avec la clé de secours notée sur papier :")
		fmt.Fprintln(sortie, `  kassmedical.exe -restaurer `+strings.TrimPrefix(nom, "jour-")+` -cle "XXXX-XXXX-…"`)
		return err
	}
	if err != nil {
		return err
	}
	fmt.Fprintln(sortie, "Les données sont revenues à la sauvegarde "+strings.TrimPrefix(nom, "jour-")+".")
	fmt.Fprintln(sortie, "L'état d'avant est gardé dans "+cote+".")
	return nil
}

// basesASauvegarder renvoie toutes les bases ouvertes par le serveur :
// celle de la plateforme et celle de chaque clinique.
func basesASauvegarder(registre *clinique.Registre, plat *plateforme.Plateforme) func() ([]sauvegarde.Base, error) {
	return func() ([]sauvegarde.Base, error) {
		bases := []sauvegarde.Base{{Fichier: "plateforme.db", DB: plat.DB}}
		codes, err := registre.Codes()
		if err != nil {
			return nil, err
		}
		for _, code := range codes {
			c, err := registre.Ouvrir(code)
			if err != nil {
				return nil, err
			}
			bases = append(bases, sauvegarde.Base{Fichier: filepath.Join("cliniques", code+".db"), DB: c.DB})
		}
		return bases, nil
	}
}

// executer fait tourner le serveur jusqu'à la fermeture de arret (service
// Windows) ou pour toujours (fenêtre de commande).
func executer(o *options, arret <-chan struct{}) {
	exe, err := os.Executable()
	if err != nil {
		arreter(err)
	}
	if o.donnees == "" {
		o.donnees = filepath.Join(filepath.Dir(exe), "donnees")
	}

	// Au démarrage, personne n'est encore connecté : c'est le meilleur
	// moment pour installer une nouvelle version.
	maj := miseajour.Nouveau()
	miseajour.Nettoyer(exe)
	if maj.Active() && o.majAuto {
		fmt.Printf("kassMedical+ version n° %d. Recherche d'une mise à jour…\n", maj.Actuelle)
		if installerAuDemarrage(maj, exe, o.donnees) {
			redemarrer(exe)
		}
	} else if !maj.Active() {
		o.majAuto = false
	}

	registre, err := clinique.NouveauRegistre(o.donnees)
	if err != nil {
		arreter(err)
	}
	if !o.enLigne {
		// Chaque changement est noté pour partir vers le serveur en ligne.
		// Les anciennes fiches patients passent ensuite en majuscules
		// (une seule fois : il n'y a plus rien à faire après).
		registre.Preparer = func(db *sql.DB) error {
			if err := synchro.Preparer(db); err != nil {
				return err
			}
			if n, err := patients.MettreEnMajuscules(db); err != nil {
				log.Printf("fiches patients en majuscules : %v", err)
			} else if n > 0 {
				log.Printf("%d fiche(s) patient mise(s) en majuscules", n)
			}
			return nil
		}
	} else {
		// Les lignes du dossier médical sont notées pour partir vers
		// les autres sites du même groupe.
		registre.Preparer = synchro.PreparerGroupe
	}
	defer registre.Fermer()

	plat, err := plateforme.Ouvrir(o.donnees)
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

	adresse := fmt.Sprintf(":%d", o.port)
	schema := "http"
	if o.https || o.certificat != "" {
		schema = "https"
	}
	url := fmt.Sprintf("%s://localhost:%d", schema, o.port)
	if o.enLigne {
		// Une autre adresse que celle du serveur de la clinique : sur un même
		// ordinateur d'essai, les deux connexions ne se mélangent pas.
		url = fmt.Sprintf("%s://127.0.0.1:%d", schema, o.port)
	}
	app := &serveur.Serveur{Cliniques: registre, Plateforme: plat, EnLigne: o.enLigne, Service: enService, EnvoiImmediat: true}
	srv := &http.Server{
		Addr:              adresse,
		Handler:           app.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	if schema == "https" {
		var cert tls.Certificate
		if o.certificat != "" {
			cert, err = certificat.Fichiers(o.certificat, o.cleCert)
		} else {
			cert, app.EmpreinteCertificat, err = certificat.Maison(o.donnees)
		}
		if err != nil {
			arreter(fmt.Errorf("certificat HTTPS : %w", err))
		}
		srv.TLSConfig = &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
		if app.EmpreinteCertificat != "" {
			fmt.Println("HTTPS avec le certificat fait maison. Empreinte : " + app.EmpreinteCertificat)
			fmt.Println("(elle est ajoutée aux clés de liaison des cliniques)")
		}
	} else if o.enLigne {
		fmt.Println("Attention : serveur en ligne sans HTTPS (ajoutez -https), à réserver aux essais.")
	}
	if o.majAuto {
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
			if err := miseajour.Sauvegarder(o.donnees, numero); err != nil {
				fmt.Println("Attention : sauvegarde impossible : " + err.Error())
			}
			redemarrer(exe)
		}
		go maj.Surveiller(context.Background())
	}
	go sauvegarde.ChaqueJour(context.Background(), o.donnees, basesASauvegarder(registre, plat),
		func(m string) { fmt.Println(m) })
	if o.enLigne {
		fmt.Println("Serveur en ligne : il reçoit la copie des données des cliniques.")
		// Téléconsultation : les appels passent par ici.
		if enService {
			ouvrirPareFeuAppels(o.portAppels)
		}
		app.DemarrerAppels(o.donnees, o.portAppels, o.adressePub)
		// Médecins en téléconsultation depuis chez eux : leurs demandes
		// attendent ici le serveur de leur clinique.
		app.Relais = relais.Nouveau()
		go app.SuivreAbonnementsEnBoucle(context.Background())
	} else {
		go app.SynchroniserEnBoucle(context.Background())
		go app.SuivreMobileEnBoucle(context.Background())
		go app.RelayerEnBoucle(context.Background())
		go app.RelayerMedecinsEnBoucle(context.Background())
	}
	fmt.Println("kassMedical+ est démarré. Ouvrez " + url + " dans votre navigateur.")
	fmt.Println("Données : " + o.donnees)
	if !enService {
		fmt.Println("Pour arrêter : fermez cette fenêtre ou appuyez sur Ctrl+C.")
	}
	if o.navigateur {
		go ouvrirNavigateur(url)
	}
	if arret != nil {
		go func() {
			<-arret
			ctx, annuler := context.WithTimeout(context.Background(), 10*time.Second)
			defer annuler()
			srv.Shutdown(ctx)
		}()
	}
	if schema == "https" {
		// Une adresse tapée en http:// est renvoyée vers https://.
		var l net.Listener
		if l, err = net.Listen("tcp", adresse); err == nil {
			err = srv.Serve(certificat.Ecouter(l, srv.TLSConfig))
		}
	} else {
		err = srv.ListenAndServe()
	}
	if err != http.ErrServerClosed {
		arreter(err)
	}
	if arret != nil {
		select {
		case <-arret:
			fmt.Println("kassMedical+ est arrêté.")
			return
		default:
		}
	}
	select {} // arrêt pour mise à jour : Redemarrer termine le programme
}

// redemarrer lance la nouvelle version après une mise à jour et termine
// celle-ci. En service, Windows relance le service tout seul après un
// arrêt anormal (voir l'installation) : il suffit de s'arrêter.
func redemarrer(exe string) {
	if enService {
		fmt.Println("Redémarrage du service…")
		os.Exit(1)
	}
	relancer(exe)
	os.Exit(0)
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
	if enService {
		os.Exit(1)
	}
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
