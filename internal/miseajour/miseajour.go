// Package miseajour met kassMedical+ à jour tout seul.
//
// Chaque nouvelle version est publiée sur un dépôt GitHub public, qui ne
// contient que les programmes : jamais le code, jamais de données. Avec
// le programme, on publie une fiche (derniere.json) qui donne son numéro
// et son empreinte SHA-256. La fiche est signée avec une clé secrète
// (Ed25519) gardée dans les secrets GitHub ; seule la clé publique est
// dans le programme. Un faux programme déposé par un pirate serait donc
// refusé : sa fiche n'aurait pas la bonne signature.
package miseajour

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"
)

// Numero est le numéro de cette version, donné à la construction par
// l'intégration continue (-ldflags "-X …/miseajour.Numero=42"). Une
// version construite à la main vaut 0 et ne se met jamais à jour.
var Numero = "0"

// Depot est le dépôt GitHub public où sont publiées les versions.
const Depot = "christiankass/kassmedical-versions"

// ClePublique vérifie la signature des fiches de version. Elle est créée
// par le propriétaire avec la commande cle (cmd/cle) ; tant qu'elle est
// vide, le programme ne se met pas à jour.
const ClePublique = "0en7VyeMIGcmPkVjueiRuDuHkZX6ocKOr/IsEpLBR6I="

// Fiche décrit une version publiée.
type Fiche struct {
	Numero int    `json:"numero"`
	Date   string `json:"date"`
	Sha256 string `json:"sha256"`
	Taille int64  `json:"taille"`
	Notes  string `json:"notes"`
}

// Etat est ce que l'écran affiche.
type Etat struct {
	Actuelle   int    `json:"actuelle"`
	Disponible *Fiche `json:"disponible"`
	VerifieLe  string `json:"verifieLe"`
	Erreur     string `json:"erreur"`
	EnCours    bool   `json:"enCours"` // téléchargement ou installation
	// Avancement du téléchargement, en octets, pour la barre de l'écran.
	Telecharge int64 `json:"telecharge"`
	Total      int64 `json:"total"`
}

// Gestionnaire vérifie et installe les mises à jour.
type Gestionnaire struct {
	Actuelle int
	Base     string // adresse des publications, sans « / » final
	Cle      ed25519.PublicKey
	Client   *http.Client

	mu   sync.Mutex
	etat Etat
}

// Nouveau renvoie le gestionnaire de la version en cours.
func Nouveau() *Gestionnaire {
	n, _ := strconv.Atoi(Numero)
	cle, _ := base64.StdEncoding.DecodeString(ClePublique)
	g := &Gestionnaire{
		Actuelle: n,
		Base:     "https://github.com/" + Depot + "/releases",
		Cle:      ed25519.PublicKey(cle),
		Client:   &http.Client{Timeout: 10 * time.Minute},
	}
	// Pour les essais : un autre serveur de publications. Les fiches
	// restent vérifiées avec la même clé publique.
	if base := os.Getenv("KM_MISE_A_JOUR_URL"); base != "" {
		g.Base = base
	}
	g.etat.Actuelle = n
	return g
}

// Active dit si cette version peut se mettre à jour.
func (g *Gestionnaire) Active() bool {
	return g.Actuelle > 0 && len(g.Cle) == ed25519.PublicKeySize
}

// Etat renvoie l'état actuel.
func (g *Gestionnaire) Etat() Etat {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.etat
}

// ErrSignature signale une fiche dont la signature est fausse.
var ErrSignature = errors.New("la signature de la mise à jour est invalide")

// Verifier regarde s'il existe une version plus récente. Elle renvoie la
// fiche de cette version, ou nil.
func (g *Gestionnaire) Verifier(ctx context.Context) (*Fiche, error) {
	fiche, err := g.lireFiche(ctx)
	g.mu.Lock()
	defer g.mu.Unlock()
	g.etat.VerifieLe = time.Now().UTC().Format(time.RFC3339)
	if err != nil {
		g.etat.Erreur = err.Error()
		return nil, err
	}
	g.etat.Erreur = ""
	if fiche.Numero <= g.Actuelle {
		g.etat.Disponible = nil
		return nil, nil
	}
	g.etat.Disponible = fiche
	return fiche, nil
}

func (g *Gestionnaire) lireFiche(ctx context.Context) (*Fiche, error) {
	brut, err := g.lire(ctx, g.Base+"/latest/download/derniere.json", 64<<10)
	if err != nil {
		return nil, err
	}
	sig64, err := g.lire(ctx, g.Base+"/latest/download/derniere.json.sig", 1<<10)
	if err != nil {
		return nil, err
	}
	sig, err := base64.StdEncoding.DecodeString(string(sig64))
	if err != nil || len(g.Cle) != ed25519.PublicKeySize || !ed25519.Verify(g.Cle, brut, sig) {
		return nil, ErrSignature
	}
	var f Fiche
	if err := json.Unmarshal(brut, &f); err != nil {
		return nil, fmt.Errorf("fiche de version illisible : %w", err)
	}
	if f.Numero <= 0 || len(f.Sha256) != 64 || f.Taille <= 0 || f.Taille > 500<<20 {
		return nil, errors.New("fiche de version incomplète")
	}
	return &f, nil
}

func (g *Gestionnaire) lire(ctx context.Context, url string, max int64) ([]byte, error) {
	ctx, annuler := context.WithTimeout(ctx, 30*time.Second)
	defer annuler()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	rep, err := g.Client.Do(req)
	if err != nil {
		return nil, errors.New("impossible de joindre le serveur des mises à jour (pas d'internet ?)")
	}
	defer rep.Body.Close()
	if rep.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("le serveur des mises à jour répond %d", rep.StatusCode)
	}
	return io.ReadAll(io.LimitReader(rep.Body, max))
}

// Telecharger récupère le programme de la fiche dans le dossier donné et
// vérifie son empreinte. Elle renvoie le chemin du fichier téléchargé.
func (g *Gestionnaire) Telecharger(ctx context.Context, f *Fiche, dossier string) (string, error) {
	url := fmt.Sprintf("%s/download/n%d/kassmedical.exe", g.Base, f.Numero)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	rep, err := g.Client.Do(req)
	if err != nil {
		return "", errors.New("le téléchargement de la mise à jour a échoué")
	}
	defer rep.Body.Close()
	if rep.StatusCode != http.StatusOK {
		return "", fmt.Errorf("le serveur des mises à jour répond %d", rep.StatusCode)
	}
	chemin := filepath.Join(dossier, "kassmedical.nouveau.exe")
	fichier, err := os.OpenFile(chemin, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	g.avancer(0, f.Taille)
	n, err := io.Copy(io.MultiWriter(fichier, h, &compteur{g: g, total: f.Taille}), io.LimitReader(rep.Body, f.Taille+1))
	if e := fichier.Close(); err == nil {
		err = e
	}
	if err == nil && (n != f.Taille || hex.EncodeToString(h.Sum(nil)) != f.Sha256) {
		err = errors.New("le fichier téléchargé est abîmé ou ne correspond pas à la version annoncée")
	}
	if err != nil {
		os.Remove(chemin)
		return "", err
	}
	return chemin, nil
}

// compteur note l'avancement du téléchargement au fil de l'écriture.
type compteur struct {
	g     *Gestionnaire
	n     int64
	total int64
}

func (c *compteur) Write(p []byte) (int, error) {
	c.n += int64(len(p))
	c.g.avancer(c.n, c.total)
	return len(p), nil
}

func (g *Gestionnaire) avancer(n, total int64) {
	g.mu.Lock()
	g.etat.Telecharge, g.etat.Total = n, total
	g.mu.Unlock()
}

// Remplacer met le nouveau programme à la place de l'actuel. Windows
// permet de renommer un programme en cours d'exécution : l'actuel devient
// « kassmedical.ancien.exe », effacé au prochain démarrage. Si cet ancien
// tourne encore (une fenêtre kassMedical+ restée ouverte), on prend un
// autre nom.
func Remplacer(exe, nouveau string) error {
	ancien := cheminAncien(exe)
	if os.Remove(ancien) != nil && fichierExiste(ancien) {
		ancien = filepath.Join(filepath.Dir(exe), fmt.Sprintf("kassmedical.ancien-%d.exe", time.Now().UnixNano()))
	}
	if err := os.Rename(exe, ancien); err != nil {
		return err
	}
	if err := os.Rename(nouveau, exe); err != nil {
		os.Rename(ancien, exe)
		return err
	}
	return nil
}

// Nettoyer efface les anciens programmes laissés par les mises à jour
// (ceux qui tournent encore restent jusqu'à la prochaine fois).
func Nettoyer(exe string) {
	os.Remove(cheminAncien(exe))
	anciens, _ := filepath.Glob(filepath.Join(filepath.Dir(exe), "kassmedical.ancien-*.exe"))
	for _, a := range anciens {
		os.Remove(a)
	}
}

func fichierExiste(chemin string) bool {
	_, err := os.Stat(chemin)
	return err == nil
}

func cheminAncien(exe string) string {
	return filepath.Join(filepath.Dir(exe), "kassmedical.ancien.exe")
}

// Installer télécharge la version disponible et remplace le programme.
// Ensuite, il ne reste qu'à redémarrer.
func (g *Gestionnaire) Installer(ctx context.Context, exe string) (*Fiche, error) {
	g.mu.Lock()
	f := g.etat.Disponible
	if f == nil || g.etat.EnCours {
		g.mu.Unlock()
		return nil, errors.New("aucune mise à jour à installer")
	}
	g.etat.EnCours = true
	g.mu.Unlock()
	termine := func(err error) {
		g.mu.Lock()
		g.etat.EnCours = false
		if err != nil {
			g.etat.Erreur = err.Error()
		}
		g.mu.Unlock()
	}
	nouveau, err := g.Telecharger(ctx, f, filepath.Dir(exe))
	if err == nil {
		err = Remplacer(exe, nouveau)
	}
	termine(err)
	if err != nil {
		return nil, err
	}
	return f, nil
}

// Surveiller vérifie au démarrage puis toutes les 6 heures, jusqu'à la
// fin du contexte.
func (g *Gestionnaire) Surveiller(ctx context.Context) {
	if !g.Active() {
		return
	}
	for {
		g.Verifier(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(6 * time.Hour):
		}
	}
}
