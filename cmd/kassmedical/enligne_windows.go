package main

import (
	"fmt"
	"github.com/christiankass/kassmedical-plus/internal/appel"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"

	"github.com/christiankass/kassmedical-plus/internal/certificat"
)

// Le serveur en ligne a son propre service, son propre dossier de
// programme et ses propres données : il peut tourner sur un ordinateur
// (le VPS) qui héberge déjà d'autres sites, et même à côté du serveur
// d'une clinique pour les essais.
const (
	nomServiceEnLigne = "kassmedical-en-ligne"
	nomAfficheEnLigne = "kassMedical+ en ligne"
	portEnLigne       = 8443
)

func dossierEnLigne() string { return filepath.Join(os.Getenv("ProgramData"), nomAfficheEnLigne) }
func programmeEnLigne() string {
	return filepath.Join(os.Getenv("ProgramFiles"), nomAfficheEnLigne, "kassmedical.exe")
}

// installerEnLigne installe (ou réinstalle, en gardant les données) le
// serveur en ligne comme service Windows, en HTTPS sur le port donné.
func installerEnLigne(port int) {
	fmt.Printf("Installation du serveur en ligne kassMedical+ (port %d)…\n", port)
	if serviceExiste(nomServiceEnLigne) {
		fmt.Print("  - Arrêt de l'installation précédente (les données sont gardées)… ")
		if err := retirerServiceNomme(nomServiceEnLigne); err != nil {
			fmt.Println("échec")
			patienter("Erreur : " + err.Error())
			return
		}
		fmt.Println("ok")
	}
	if etatPort(port) != portLibre {
		patienter(fmt.Sprintf("Le port %d est déjà utilisé par un autre programme de ce serveur.\n", port) +
			"Choisissez-en un autre, par exemple : kassmedical.exe -installer-en-ligne -port 9443")
		return
	}
	source, err := os.Executable()
	if err != nil {
		patienter("Erreur : " + err.Error())
		return
	}
	programme := programmeEnLigne()
	donnees := filepath.Join(dossierEnLigne(), "donnees")
	empreinte := ""
	etapes := []struct {
		texte string
		faire func() error
	}{
		{"Copie du programme", func() error { return copierProgramme(source, programme) }},
		{"Dossier des données", func() error { return os.MkdirAll(donnees, 0o755) }},
		{"Certificat HTTPS", func() (err error) {
			_, empreinte, err = certificat.Maison(donnees)
			return err
		}},
		{"Création du service Windows", func() error {
			return creerServiceNomme(nomServiceEnLigne, mgr.Config{
				DisplayName: nomAfficheEnLigne,
				Description: "Serveur en ligne kassMedical+ : il reçoit la copie des données des cliniques.",
				StartType:   mgr.StartAutomatic,
			}, programme, "-en-ligne", "-https", "-port", strconv.Itoa(port), "-donnees", donnees)
		}},
		{fmt.Sprintf("Ouverture du port %d dans le pare-feu", port), func() error { return ouvrirPortPareFeu(port) }},
		{"Démarrage", func() error { return demarrerService(nomServiceEnLigne) }},
	}
	for _, e := range etapes {
		fmt.Printf("  - %s… ", e.texte)
		if err := e.faire(); err != nil {
			fmt.Println("échec")
			patienter("Erreur : " + err.Error())
			return
		}
		fmt.Println("ok")
	}
	fmt.Print("  - Attente du serveur… ")
	if attendreService(port, 2*time.Minute) {
		fmt.Println("ok")
	} else {
		fmt.Println("pas encore de réponse (voir " + filepath.Join(dossierEnLigne(), "journal-serveur.txt") + ")")
	}
	resume := []string{
		"Serveur en ligne kassMedical+ installé.",
		"Adresse pour les cliniques : https://<adresse IP de ce serveur>:" + strconv.Itoa(port),
		"Sur ce serveur : https://127.0.0.1:" + strconv.Itoa(port) + " (premier compte administrateur, sans code)",
		"Empreinte du certificat : " + empreinte,
		"(elle est ajoutée toute seule aux clés de liaison des cliniques)",
		"Données et sauvegardes : " + donnees,
		"Journal : " + filepath.Join(dossierEnLigne(), "journal-serveur.txt"),
	}
	os.WriteFile(filepath.Join(dossierEnLigne(), "installation.txt"),
		[]byte(strings.Join(resume, "\r\n")+"\r\n"), 0o644)
	fmt.Println()
	for _, l := range resume {
		fmt.Println(l)
	}
	fmt.Println()
	fmt.Println("Le navigateur va afficher un avertissement de sécurité : c'est normal avec une")
	fmt.Println("adresse IP. Cliquez sur « Paramètres avancés », puis « Continuer vers 127.0.0.1 ».")
	ouvrirNavigateur("https://127.0.0.1:" + strconv.Itoa(port))
	patienter("")
}

// ouvrirPortPareFeu autorise les connexions entrantes sur ce port TCP.
func ouvrirPortPareFeu(port int) error {
	exec.Command("netsh", "advfirewall", "firewall", "delete", "rule", "name="+nomAfficheEnLigne).Run()
	return exec.Command("netsh", "advfirewall", "firewall", "add", "rule", "name="+nomAfficheEnLigne,
		"dir=in", "action=allow", "protocol=TCP", "localport="+strconv.Itoa(port), "enable=yes", "profile=any").Run()
}

// nomPareFeuAppels est le nom de la règle du pare-feu des appels.
const nomPareFeuAppels = "kassMedical+ appels"

// ouvrirPareFeuAppels autorise le relais des appels de téléconsultation :
// son port en UDP et TCP, et la plage de ports des appels en UDP. Le
// service le refait à chaque démarrage : une mise à jour suffit.
func ouvrirPareFeuAppels(port int) {
	exec.Command("netsh", "advfirewall", "firewall", "delete", "rule", "name="+nomPareFeuAppels).Run()
	p := strconv.Itoa(port)
	plage := strconv.Itoa(appel.PremierPort) + "-" + strconv.Itoa(appel.DernierPort)
	for _, r := range [][2]string{{"UDP", p + "," + plage}, {"TCP", p}} {
		if err := exec.Command("netsh", "advfirewall", "firewall", "add", "rule", "name="+nomPareFeuAppels,
			"dir=in", "action=allow", "protocol="+r[0], "localport="+r[1], "enable=yes", "profile=any").Run(); err != nil {
			fmt.Println("Pare-feu des appels (" + r[0] + ") : " + err.Error())
		}
	}
}

// desinstallerEnLigne retire le service du serveur en ligne et son
// programme. Les données restent dans ProgramData.
func desinstallerEnLigne() {
	fmt.Println("Désinstallation du serveur en ligne kassMedical+…")
	if err := retirerServiceNomme(nomServiceEnLigne); err != nil {
		fmt.Println("Service : " + err.Error())
	}
	exec.Command("netsh", "advfirewall", "firewall", "delete", "rule", "name="+nomAfficheEnLigne).Run()
	exec.Command("netsh", "advfirewall", "firewall", "delete", "rule", "name="+nomPareFeuAppels).Run()
	fmt.Println("C'est fait. Les données restent dans " + dossierEnLigne() + ".")
	exec.Command("cmd", "/c", "ping -n 4 127.0.0.1 >nul & rmdir /s /q \""+filepath.Dir(programmeEnLigne())+"\"").Start()
	time.Sleep(5 * time.Second)
}

// restaurerService arrête le service, remet la sauvegarde, puis le
// relance.
func restaurerService(nom, donnees, sauvegarde, cle string) {
	if sauvegarde != "liste" {
		fmt.Print("Arrêt de kassMedical+… ")
		if err := arreterService(nom); err != nil {
			fmt.Println("échec")
			patienter("Erreur : " + err.Error())
			return
		}
		fmt.Println("ok")
	}
	err := restaurerSauvegarde(donnees, sauvegarde, cle, os.Stdout)
	if sauvegarde != "liste" {
		fmt.Print("Redémarrage de kassMedical+… ")
		if e := demarrerService(nom); e != nil {
			fmt.Println("échec : " + e.Error())
		} else {
			fmt.Println("ok")
		}
	}
	if err != nil {
		patienter("Erreur : " + err.Error())
		return
	}
	patienter("")
}

func arreterService(nom string) error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.OpenService(nom)
	if err != nil {
		return err
	}
	defer s.Close()
	if st, err := s.Query(); err == nil && st.State == svc.Stopped {
		return nil
	}
	if _, err := s.Control(svc.Stop); err != nil {
		return err
	}
	attendreArret(s, 30*time.Second)
	if st, err := s.Query(); err == nil && st.State != svc.Stopped {
		return fmt.Errorf("le service ne s'est pas arrêté")
	}
	return nil
}
