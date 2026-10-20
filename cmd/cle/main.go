// Commande cle : crée la paire de clés qui signe les mises à jour.
//
// Elle est lancée une seule fois, par le propriétaire de kassMedical+, sur
// son ordinateur : la clé secrète ne passe ainsi par personne d'autre. Elle
// écrit deux fichiers à côté d'elle :
//   - cle-secrete.txt, à coller dans le secret GitHub KM_CLE_SIGNATURE puis
//     à effacer ;
//   - cle-publique.txt, qui va dans le code (miseajour.ClePublique). Elle
//     peut être montrée à tout le monde.
package main

import (
	"bufio"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
)

func main() {
	err := creer()
	if err != nil {
		fmt.Println("Erreur :", err)
	}
	fmt.Println()
	fmt.Println("Appuyez sur Entrée pour fermer cette fenêtre.")
	bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil {
		os.Exit(1)
	}
}

func creer() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	dossier := filepath.Dir(exe)
	secrete := filepath.Join(dossier, "cle-secrete.txt")
	publique := filepath.Join(dossier, "cle-publique.txt")
	if _, err := os.Stat(secrete); err == nil {
		return fmt.Errorf("%s existe déjà : rien n'a été changé", secrete)
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	if err := os.WriteFile(secrete, []byte(base64.StdEncoding.EncodeToString(priv.Seed())), 0o600); err != nil {
		return err
	}
	if err := os.WriteFile(publique, []byte(base64.StdEncoding.EncodeToString(pub)), 0o644); err != nil {
		return err
	}
	fmt.Println("Les clés sont créées :")
	fmt.Println("  -", secrete, "(SECRÈTE : ne la montrez à personne)")
	fmt.Println("  -", publique, "(vous pouvez l'envoyer à Claude)")
	return nil
}
