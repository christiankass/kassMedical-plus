package main

import (
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"

	"github.com/christiankass/kassmedical-plus/internal/miseajour"
)

const (
	nomService      = "kassmedical"
	nomAffiche      = "kassMedical+"
	cleDesinstaller = `Software\Microsoft\Windows\CurrentVersion\Uninstall\kassMedical+`
)

// portsPossibles sont essayés dans l'ordre : un autre programme de
// l'ordinateur utilise parfois déjà le 8080.
var portsPossibles = []int{8080, 8580, 8780, 9080, 18080}

// Emplacements de l'installation : le programme dans « Program Files »,
// les données (bases, sauvegardes, journal du serveur) dans « ProgramData ».
func dossierProgramme() string { return filepath.Join(os.Getenv("ProgramFiles"), nomAffiche) }
func dossierCommun() string    { return filepath.Join(os.Getenv("ProgramData"), nomAffiche) }
func donneesInstallees() string {
	return filepath.Join(dossierCommun(), "donnees")
}
func fichierPort() string { return filepath.Join(dossierCommun(), "port.txt") }

// portInstalle est le port choisi à l'installation.
func portInstalle() int {
	if b, err := os.ReadFile(fichierPort()); err == nil {
		if p, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil {
			return p
		}
	}
	return portsPossibles[0]
}

func adresse(port int) string { return fmt.Sprintf("http://localhost:%d", port) }
func adresseLocale() string   { return adresse(portInstalle()) }

// lancerWindows décide quoi faire sous Windows. Il renvoie faux quand le
// programme doit tourner dans la fenêtre de commande, comme avant.
func lancerWindows(o *options) bool {
	if service, _ := svc.IsWindowsService(); service {
		executerService(o)
		return true
	}
	switch {
	case o.fenetre:
		// Lancé par le raccourci : pas de fenêtre noire, seulement l'application.
		windows.NewLazySystemDLL("kernel32.dll").NewProc("FreeConsole").Call()
		if o.admin {
			ouvrirFenetre(adresseLocale()+"/#/admin", nomAdministration)
		} else {
			ouvrirFenetre(adresseLocale(), nomAffiche)
		}
		return true
	case o.installerEL:
		preparerConsole()
		port := portEnLigne
		if o.portDonne {
			port = o.port
		}
		commeAdministrateur(fmt.Sprintf("-installer-en-ligne -port %d", port), func() { installerEnLigne(port) })
		return true
	case o.desinstalEL:
		preparerConsole()
		commeAdministrateur("-desinstaller-en-ligne", desinstallerEnLigne)
		return true
	case o.restaurer != "" && o.donnees == "" && (o.enLigne || serviceInstalle()):
		// Les données du service : on l'arrête, on restaure, on le relance.
		preparerConsole()
		option := "-restaurer " + o.restaurer
		if o.cle != "" {
			option += ` -cle "` + o.cle + `"`
		}
		nom, donnees := nomService, donneesInstallees()
		if o.enLigne {
			option += " -en-ligne"
			nom, donnees = nomServiceEnLigne, filepath.Join(dossierEnLigne(), "donnees")
		}
		commeAdministrateur(option, func() { restaurerService(nom, donnees, o.restaurer, o.cle) })
		return true
	case o.voirCle && o.donnees == "" && (o.enLigne || serviceInstalle() || existe(filepath.Join(donneesInstallees(), "plateforme.db"))):
		// La clé est dans ProgramData, réservé aux administrateurs.
		preparerConsole()
		option, donnees := "-cle-sauvegardes", donneesInstallees()
		if o.enLigne {
			option, donnees = option+" -en-ligne", filepath.Join(dossierEnLigne(), "donnees")
		}
		commeAdministrateur(option, func() {
			if err := montrerCle(donnees, os.Stdout); err != nil {
				patienter("Erreur : " + err.Error())
				return
			}
			patienter("")
		})
		return true
	case o.motDePasse && o.donnees == "" && o.enLigne:
		preparerConsole()
		commeAdministrateur("-mot-de-passe-admin -en-ligne", func() {
			if err := changerMotDePasseAdmin(filepath.Join(dossierEnLigne(), "donnees"), os.Stdin, os.Stdout); err != nil {
				patienter("Erreur : " + err.Error())
				return
			}
			patienter("")
		})
		return true
	case o.desinstaller:
		preparerConsole()
		commeAdministrateur("-desinstaller", desinstaller)
		return true
	case o.installer:
		preparerConsole()
		commeAdministrateur("-installer", installer)
		return true
	case o.motDePasse && o.donnees == "" && (serviceInstalle() || existe(filepath.Join(donneesInstallees(), "plateforme.db"))):
		// Les données du service sont dans ProgramData, réservé aux administrateurs.
		preparerConsole()
		commeAdministrateur("-mot-de-passe-admin", func() {
			if err := changerMotDePasseAdmin(donneesInstallees(), os.Stdin, os.Stdout); err != nil {
				patienter("Erreur : " + err.Error())
				return
			}
			patienter("")
		})
		return true
	case o.nombre > 0:
		// Des options : on garde la fenêtre (essais, serveur en ligne).
		return false
	}
	// Double-clic sur kassmedical.exe.
	preparerConsole()
	if serviceInstalle() {
		demarrerSiArrete()
		if attendreService(portInstalle(), 30*time.Second) {
			fmt.Println("kassMedical+ est déjà installé : ouverture…")
			ouvrirApplication()
			time.Sleep(time.Second)
			return true
		}
		// Il ne répond pas, ou un autre programme répond à sa place :
		// l'installation est refaite (les données sont gardées).
		fmt.Println("kassMedical+ ne répond pas : réparation de l'installation…")
	}
	commeAdministrateur("-installer", installer)
	return true
}

// ---------- Le service ----------

type serviceKM struct{ o *options }

func executerService(o *options) {
	enService = true
	o.navigateur = false
	dossier, nom := dossierCommun(), nomService
	if o.enLigne {
		dossier, nom = dossierEnLigne(), nomServiceEnLigne
	}
	if o.donnees == "" {
		o.donnees = filepath.Join(dossier, "donnees")
	}
	os.MkdirAll(o.donnees, 0o755)
	// Ce que le serveur écrit va dans un fichier, faute de fenêtre.
	if f, err := os.OpenFile(filepath.Join(dossier, "journal-serveur.txt"),
		os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
		os.Stdout, os.Stderr = f, f
		fmt.Printf("\n----- %s -----\n", time.Now().Format("02/01/2006 15:04:05"))
	}
	if !o.enLigne {
		go raccourcisAJour()
	}
	if err := svc.Run(nom, &serviceKM{o}); err != nil {
		fmt.Println("Erreur du service : " + err.Error())
		os.Exit(1)
	}
}

// Execute est appelé par Windows : il démarre le serveur puis attend
// l'ordre d'arrêt (arrêt du service ou de l'ordinateur).
func (s *serviceKM) Execute(_ []string, ordres <-chan svc.ChangeRequest, etat chan<- svc.Status) (bool, uint32) {
	etat <- svc.Status{State: svc.StartPending}
	arret := make(chan struct{})
	fini := make(chan struct{})
	go func() {
		executer(s.o, arret)
		close(fini)
	}()
	etat <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	for {
		select {
		case o := <-ordres:
			switch o.Cmd {
			case svc.Interrogate:
				etat <- o.CurrentStatus
			case svc.Stop, svc.Shutdown:
				etat <- svc.Status{State: svc.StopPending, WaitHint: 20000}
				close(arret)
				select {
				case <-fini:
				case <-time.After(20 * time.Second):
				}
				return false, 0
			}
		case <-fini:
			// Arrêt inattendu : un code d'erreur fait relancer le service.
			return true, 1
		}
	}
}

// ---------- Installation ----------

// commeAdministrateur exécute f si le programme a les droits
// d'administrateur ; sinon, il se relance en les demandant (fenêtre
// « Voulez-vous autoriser… » de Windows).
func commeAdministrateur(option string, f func()) {
	if windows.GetCurrentProcessToken().IsElevated() {
		f()
		return
	}
	exe, _ := os.Executable()
	fmt.Println("Windows va demander une autorisation pour kassMedical+ : répondez Oui.")
	err := windows.ShellExecute(0, windows.StringToUTF16Ptr("runas"), windows.StringToUTF16Ptr(exe),
		windows.StringToUTF16Ptr(option), windows.StringToUTF16Ptr(filepath.Dir(exe)), windows.SW_NORMAL)
	if err != nil {
		patienter("Autorisation refusée : rien n'a été fait.")
	}
}

func installer() {
	fmt.Println("Installation de kassMedical+ sur cet ordinateur…")
	if serviceInstalle() {
		demarrerSiArrete()
		if attendreService(portInstalle(), 30*time.Second) {
			fmt.Println("kassMedical+ est déjà installé.")
			ouvrirApplication()
			patienter("")
			return
		}
		fmt.Print("  - Retrait de l'installation qui ne répond pas… ")
		if err := retirerService(); err != nil {
			fmt.Println("échec")
			patienter("Erreur : " + err.Error())
			return
		}
		fmt.Println("ok")
	}
	port := 0
	for _, p := range portsPossibles {
		switch etatPort(p) {
		case portLibre:
			port = p
		case portKassMedical:
			patienter(fmt.Sprintf("Une ancienne fenêtre noire de kassMedical+ est ouverte (port %d).\n", p) +
				"Fermez-la, puis double-cliquez de nouveau sur kassmedical.exe.")
			return
		}
		if port != 0 {
			break
		}
		fmt.Printf("  - Le port %d est déjà pris par un autre programme : on en essaie un autre.\n", p)
	}
	if port == 0 {
		patienter("Aucun port libre trouvé pour kassMedical+.")
		return
	}
	source, err := os.Executable()
	if err != nil {
		patienter("Erreur : " + err.Error())
		return
	}
	programme := filepath.Join(dossierProgramme(), "kassmedical.exe")
	etapes := []struct {
		texte string
		faire func() error
	}{
		{"Copie du programme", func() error { return copierProgramme(source, programme) }},
		{"Reprise des données", func() error { return reprendreDonnees(filepath.Join(filepath.Dir(source), "donnees")) }},
		{fmt.Sprintf("Choix du port %d", port), func() error {
			return os.WriteFile(fichierPort(), []byte(strconv.Itoa(port)), 0o644)
		}},
		{"Création du service Windows", func() error { return creerService(programme, port) }},
		{"Ouverture du pare-feu pour les autres postes", func() error { return ouvrirPareFeu(programme) }},
		{"Raccourcis sur le bureau et dans le menu Démarrer", creerRaccourcis},
		{"Inscription dans « Applications installées »", func() error { return inscrire(programme) }},
		{"Démarrage", demarrerSiArrete},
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
		fmt.Println("pas encore de réponse (il continue de démarrer)")
	}
	fmt.Println()
	fmt.Println("kassMedical+ est installé. Il démarre maintenant tout seul avec l'ordinateur,")
	fmt.Println("sans fenêtre noire. Pour l'ouvrir : l'icône kassMedical+ du bureau.")
	fmt.Println("Adresse : " + adresse(port) + " (depuis les autres postes : l'adresse de cet ordinateur, port " + strconv.Itoa(port) + ")")
	fmt.Println("Données : " + donneesInstallees())
	ouvrirApplication()
	fmt.Println()
	fmt.Println("Cette fenêtre se ferme dans 15 secondes.")
	time.Sleep(15 * time.Second)
}

func copierProgramme(source, cible string) error {
	if strings.EqualFold(filepath.Clean(source), filepath.Clean(cible)) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(cible), 0o755); err != nil {
		return err
	}
	return copierFichier(source, cible)
}

// reprendreDonnees copie les données des essais (le dossier « donnees » à
// côté du kassmedical.exe double-cliqué), si l'installation n'en a pas
// encore.
func reprendreDonnees(anciennes string) error {
	cible := donneesInstallees()
	if _, err := os.Stat(cible); err == nil {
		return nil
	}
	if _, err := os.Stat(anciennes); err != nil {
		return os.MkdirAll(cible, 0o755)
	}
	return filepath.WalkDir(anciennes, func(chemin string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(anciennes, chemin)
		vers := filepath.Join(cible, rel)
		if d.IsDir() {
			return os.MkdirAll(vers, 0o755)
		}
		return copierFichier(chemin, vers)
	})
}

func copierFichier(de, vers string) error {
	src, err := os.Open(de)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.Create(vers)
	if err != nil {
		return err
	}
	if _, err := io.Copy(dst, src); err != nil {
		dst.Close()
		return err
	}
	return dst.Close()
}

func creerService(programme string, port int) error {
	return creerServiceNomme(nomService, mgr.Config{
		DisplayName: nomAffiche,
		Description: "Serveur kassMedical+ de la clinique. Il fonctionne sans internet et envoie une copie des données au serveur en ligne.",
		StartType:   mgr.StartAutomatic,
	}, programme, "-port", strconv.Itoa(port))
}

func creerServiceNomme(nom string, config mgr.Config, programme string, args ...string) error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.CreateService(nom, programme, config, args...)
	if err != nil {
		return err
	}
	defer s.Close()
	// Après un arrêt anormal ou une mise à jour, Windows relance le service
	// au bout de 5 secondes.
	relance := mgr.RecoveryAction{Type: mgr.ServiceRestart, Delay: 5 * time.Second}
	if err := s.SetRecoveryActions([]mgr.RecoveryAction{relance, relance, relance}, 3600); err != nil {
		return err
	}
	return s.SetRecoveryActionsOnNonCrashFailures(true)
}

func ouvrirPareFeu(programme string) error {
	exec.Command("netsh", "advfirewall", "firewall", "delete", "rule", "name="+nomAffiche).Run()
	return exec.Command("netsh", "advfirewall", "firewall", "add", "rule", "name="+nomAffiche,
		"dir=in", "action=allow", "program="+programme, "enable=yes", "profile=any").Run()
}

// Les raccourcis lancent « kassmedical.exe -fenetre » : kassMedical+
// s'ouvre dans sa propre fenêtre, avec son icône K+ dans la barre des
// tâches, qu'on peut épingler. Pour tous les comptes Windows.
func cheminsRaccourcis() []string { return cheminsNommes(nomAffiche) }

// Le raccourci « kassMedical+ Administration » (-fenetre -admin) ouvre
// l'espace administrateur dans la même fenêtre, sans navigateur ni
// adresse à taper. Il n'existe que sur l'ordinateur du serveur.
const nomAdministration = nomAffiche + " Administration"

func cheminsRaccourcisAdmin() []string { return cheminsNommes(nomAdministration) }

func cheminsNommes(nom string) []string {
	return []string{
		filepath.Join(os.Getenv("PUBLIC"), "Desktop", nom),
		filepath.Join(os.Getenv("ProgramData"), `Microsoft\Windows\Start Menu\Programs`, nom),
	}
}

func programmeInstalle() string { return filepath.Join(dossierProgramme(), "kassmedical.exe") }

// ouvrirApplication ouvre la fenêtre kassMedical+ dans un processus à
// part, depuis le programme installé, pour pouvoir fermer cette console.
func ouvrirApplication() {
	if exec.Command(programmeInstalle(), "-fenetre").Start() != nil {
		ouvrirNavigateur(adresseLocale())
	}
}

func creerRaccourcis() error {
	programme := programmeInstalle()
	creerRaccourcisAdmin(programme)
	for _, c := range cheminsRaccourcis() {
		os.Remove(c + ".url")
		os.Remove(c + ".lnk")
		if creerLnk(c+".lnk", programme, "-fenetre", programme) == nil {
			continue
		}
		// Sans PowerShell : un lien internet qui ouvre le navigateur.
		contenu := "[InternetShortcut]\r\nURL=" + adresseLocale() + "\r\nIconFile=" + programme + "\r\nIconIndex=0\r\n"
		if err := os.WriteFile(c+".url", []byte(contenu), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// creerRaccourcisAdmin crée les raccourcis « kassMedical+ Administration »
// et note qu'ils ont été créés : effacés ensuite, ils ne reviennent pas.
func creerRaccourcisAdmin(programme string) {
	for _, c := range cheminsRaccourcisAdmin() {
		creerLnk(c+".lnk", programme, "-fenetre -admin", programme)
	}
	os.WriteFile(filepath.Join(dossierCommun(), marqueRaccourciAdmin), nil, 0o644)
}

const marqueRaccourciAdmin = "raccourci-admin.fait"

// creerLnk fabrique un vrai raccourci Windows (.lnk) avec PowerShell. La
// console du programme démarre réduite : on ne voit que la fenêtre.
func creerLnk(chemin, cible, arguments, icone string) error {
	q := func(t string) string { return "'" + strings.ReplaceAll(t, "'", "''") + "'" }
	script := "$r = (New-Object -ComObject WScript.Shell).CreateShortcut(" + q(chemin) + "); " +
		"$r.TargetPath = " + q(cible) + "; $r.Arguments = " + q(arguments) + "; " +
		"$r.IconLocation = " + q(icone+",0") + "; $r.Description = " + q(nomAffiche) + "; " +
		"$r.WindowStyle = 7; $r.Save()"
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	if err := cmd.Run(); err != nil {
		return err
	}
	_, err := os.Stat(chemin)
	return err
}

// raccourcisAJour refait, au démarrage du service, les raccourcis des
// installations précédentes (lien internet, puis fenêtre Edge) pour
// qu'ils ouvrent la fenêtre kassMedical+. Un raccourci effacé n'est pas
// recréé.
func raccourcisAJour() {
	a := false
	for _, c := range cheminsRaccourcis() {
		if existe(c+".url") || existe(c+".lnk") {
			a = true
		}
	}
	if !a {
		return
	}
	// Installations d'avant le raccourci de l'administration : il est
	// ajouté une fois.
	if !existe(filepath.Join(dossierCommun(), marqueRaccourciAdmin)) {
		creerRaccourcisAdmin(programmeInstalle())
	}
	cible, _ := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command",
		"(New-Object -ComObject WScript.Shell).CreateShortcut('"+cheminsRaccourcis()[0]+".lnk').Arguments").Output()
	if strings.TrimSpace(string(cible)) == "-fenetre" {
		return
	}
	if err := creerRaccourcis(); err != nil {
		fmt.Println("Raccourcis : " + err.Error())
	}
}

func inscrire(programme string) error {
	k, _, err := registry.CreateKey(registry.LOCAL_MACHINE, cleDesinstaller, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	textes := map[string]string{
		"DisplayName":     nomAffiche,
		"Publisher":       nomAffiche,
		"DisplayIcon":     programme,
		"InstallLocation": dossierProgramme(),
		"UninstallString": `"` + programme + `" -desinstaller`,
		"DisplayVersion":  strconv.Itoa(miseajour.Nouveau().Actuelle),
	}
	for nom, v := range textes {
		if err := k.SetStringValue(nom, v); err != nil {
			return err
		}
	}
	k.SetDWordValue("NoModify", 1)
	return k.SetDWordValue("NoRepair", 1)
}

// ---------- Désinstallation ----------

// desinstaller retire le service, les raccourcis et le programme. Les
// données restent dans ProgramData : rien n'est jamais effacé.
func desinstaller() {
	fmt.Println("Désinstallation de kassMedical+…")
	if err := retirerService(); err != nil {
		fmt.Println("Service : " + err.Error())
	}
	exec.Command("netsh", "advfirewall", "firewall", "delete", "rule", "name="+nomAffiche).Run()
	for _, c := range append(cheminsRaccourcis(), cheminsRaccourcisAdmin()...) {
		os.Remove(c + ".url")
		os.Remove(c + ".lnk")
	}
	os.Remove(filepath.Join(dossierCommun(), marqueRaccourciAdmin))
	registry.DeleteKey(registry.LOCAL_MACHINE, cleDesinstaller)
	fmt.Println()
	fmt.Println("kassMedical+ est désinstallé. Les données restent dans " + dossierCommun() + ".")
	// Le programme en cours ne peut pas s'effacer lui-même : une commande
	// le fait quelques secondes après sa fermeture.
	exec.Command("cmd", "/c", "ping -n 4 127.0.0.1 >nul & rmdir /s /q \""+dossierProgramme()+"\"").Start()
	time.Sleep(5 * time.Second)
}

// retirerService arrête et supprime le service, et attend que Windows
// l'ait vraiment effacé (sinon on ne peut pas le recréer).
func retirerService() error { return retirerServiceNomme(nomService) }

func retirerServiceNomme(nom string) error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.OpenService(nom)
	if err != nil {
		return nil
	}
	s.Control(svc.Stop)
	attendreArret(s, 30*time.Second)
	err = s.Delete()
	s.Close()
	if err != nil {
		return err
	}
	for i := 0; i < 40; i++ {
		if !serviceExiste(nom) {
			return nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	return errors.New("Windows n'a pas encore supprimé l'ancien service : redémarrez l'ordinateur et recommencez")
}

// ---------- Outils ----------

func existe(chemin string) bool {
	_, err := os.Stat(chemin)
	return err == nil
}

// serviceInstalle dit si le service existe. Il demande le moins de droits
// possible : mgr.Connect exige d'être administrateur et échouerait sur un
// simple double-clic.
func serviceInstalle() bool { return serviceExiste(nomService) }

func serviceExiste(nom string) bool {
	m, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return false
	}
	defer windows.CloseServiceHandle(m)
	s, err := windows.OpenService(m, windows.StringToUTF16Ptr(nom), windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return false
	}
	windows.CloseServiceHandle(s)
	return true
}

// demarrerSiArrete démarre le service s'il ne tourne pas. Sans droits
// d'administrateur, ce n'est pas grave : il démarre avec l'ordinateur.
func demarrerSiArrete() error { return demarrerService(nomService) }

func demarrerService(nom string) error {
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
	st, err := s.Query()
	if err == nil && st.State != svc.Stopped {
		return nil
	}
	if err := s.Start(); err != nil && !errors.Is(err, windows.ERROR_SERVICE_ALREADY_RUNNING) {
		return err
	}
	return nil
}

func attendreArret(s *mgr.Service, max time.Duration) {
	fin := time.Now().Add(max)
	for time.Now().Before(fin) {
		if st, err := s.Query(); err != nil || st.State == svc.Stopped {
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
}

type etat int

const (
	portLibre etat = iota
	portKassMedical
	portAutre
)

// etatPort dit si le port est libre, pris par kassMedical+ ou pris par
// un autre programme. Un programme peut écouter sur « localhost »
// seulement : on essaie donc aussi de s'y connecter.
func etatPort(port int) etat {
	if _, ok := lireConfig(port); ok {
		return portKassMedical
	}
	for _, hote := range []string{"127.0.0.1", "[::1]"} {
		if c, err := net.DialTimeout("tcp", fmt.Sprintf("%s:%d", hote, port), time.Second); err == nil {
			c.Close()
			return portAutre
		}
	}
	l, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		return portAutre
	}
	l.Close()
	return portLibre
}

// lireConfig interroge le serveur sur ce port, en IPv4 et en IPv6 :
// « localhost » mène à l'un ou à l'autre selon le navigateur, et un autre
// programme peut en tenir un seul. ok est vrai si c'est bien kassMedical+
// qui répond partout ; service dit s'il tourne comme service.
func lireConfig(port int) (service bool, ok bool) {
	for _, hote := range []string{"127.0.0.1", "[::1]"} {
		c, err := net.DialTimeout("tcp", fmt.Sprintf("%s:%d", hote, port), time.Second)
		if err != nil {
			continue // personne n'écoute à cette adresse
		}
		c.Close()
		cfg, err := configSur("http", hote, port)
		if err != nil {
			// Le serveur en ligne répond en HTTPS.
			cfg, err = configSur("https", hote, port)
		}
		if err != nil {
			return false, false
		}
		service, ok = cfg["service"] == true, true
	}
	return service, ok
}

// configSur lit /api/config. En HTTPS, le certificat n'est pas vérifié :
// c'est l'ordinateur lui-même, et le certificat est fait maison.
func configSur(schema, hote string, port int) (map[string]any, error) {
	client := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}}
	r, err := client.Get(fmt.Sprintf("%s://%s:%d/api/config", schema, hote, port))
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	var cfg map[string]any
	if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
		return nil, err
	}
	if _, nous := cfg["installation"]; !nous {
		return nil, errors.New("ce n'est pas kassMedical+")
	}
	return cfg, nil
}

// attendreService attend que le service kassMedical+ réponde sur ce port.
// Il abandonne tout de suite si un autre programme y répond.
func attendreService(port int, max time.Duration) bool {
	fin := time.Now().Add(max)
	for time.Now().Before(fin) {
		service, ok := lireConfig(port)
		if ok && service {
			return true
		}
		if !ok && etatPort(port) == portAutre {
			return false
		}
		time.Sleep(time.Second)
	}
	return false
}

// patienter affiche un message et attend Entrée, pour qu'on ait le temps
// de le lire avant que la fenêtre se ferme.
func patienter(message string) {
	if message != "" {
		fmt.Println()
		fmt.Println(message)
	}
	fmt.Println("Appuyez sur Entrée pour fermer.")
	fmt.Scanln()
}
