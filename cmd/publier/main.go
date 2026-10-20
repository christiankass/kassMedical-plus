// Commande publier : prépare la fiche signée d'une nouvelle version de
// kassMedical+ (derniere.json et derniere.json.sig), à côté du programme.
// Elle est lancée par l'intégration continue ; la clé secrète vient de la
// variable d'environnement KM_CLE_SIGNATURE (graine Ed25519 en base64).
//
//	go run ./cmd/publier -exe kassmedical.exe -numero 42 -notes "Étape 6"
package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/miseajour"
)

func main() {
	exe := flag.String("exe", "kassmedical.exe", "programme à publier")
	numero := flag.Int("numero", 0, "numéro de la version")
	notes := flag.String("notes", "", "ce qui change, en une phrase")
	flag.Parse()
	if err := publier(*exe, *numero, *notes, os.Getenv("KM_CLE_SIGNATURE")); err != nil {
		fmt.Fprintln(os.Stderr, "Erreur :", err)
		os.Exit(1)
	}
}

func publier(exe string, numero int, notes, graine64 string) error {
	if numero <= 0 {
		return fmt.Errorf("numéro de version manquant")
	}
	graine, err := base64.StdEncoding.DecodeString(graine64)
	if err != nil || len(graine) != ed25519.SeedSize {
		return fmt.Errorf("KM_CLE_SIGNATURE absente ou invalide")
	}
	cle := ed25519.NewKeyFromSeed(graine)
	attendue, _ := base64.StdEncoding.DecodeString(miseajour.ClePublique)
	if !cle.Public().(ed25519.PublicKey).Equal(ed25519.PublicKey(attendue)) {
		return fmt.Errorf("KM_CLE_SIGNATURE ne correspond pas à la clé publique du programme")
	}
	contenu, err := os.ReadFile(exe)
	if err != nil {
		return err
	}
	somme := sha256.Sum256(contenu)
	fiche, err := json.MarshalIndent(miseajour.Fiche{
		Numero: numero,
		Date:   time.Now().UTC().Format(time.RFC3339),
		Sha256: hex.EncodeToString(somme[:]),
		Taille: int64(len(contenu)),
		Notes:  notes,
	}, "", "  ")
	if err != nil {
		return err
	}
	dossier := filepath.Dir(exe)
	if err := os.WriteFile(filepath.Join(dossier, "derniere.json"), fiche, 0o644); err != nil {
		return err
	}
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(cle, fiche))
	return os.WriteFile(filepath.Join(dossier, "derniere.json.sig"), []byte(sig), 0o644)
}
