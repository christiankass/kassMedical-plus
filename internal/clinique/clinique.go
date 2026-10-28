// Package clinique gère les bases de données des cliniques.
//
// Chaque clinique a son propre fichier SQLite (donnees/cliniques/<code>.db).
// Les données d'une clinique ne sont donc jamais mélangées à celles d'une
// autre : c'est la première garantie d'isolation entre clientes.
package clinique

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/base"
)

// codeValide limite les codes de clinique à des caractères sûrs pour un
// nom de fichier (pas de « .. », de « / » ni de « \ »).
var codeValide = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,31}$`)

// ErrInconnue signale une clinique qui n'existe pas.
var ErrInconnue = errors.New("clinique inconnue")

// VersionSchema est le numéro de la dernière migration des bases de
// clinique de ce programme.
func VersionSchema() int { return len(migrations) }

// Chemin renvoie le fichier de la base d'une clinique.
func (r *Registre) Chemin(code string) string { return r.chemin(code) }

// CodeValide indique si code peut servir de code de clinique. Les codes
// d'avant le 24/10/2026 (lettres et tirets, comme bon-berger) restent
// valables.
func CodeValide(code string) bool { return codeValide.MatchString(code) }

var (
	codeNouveau = regexp.MustCompile(`^[a-z0-9]{4,12}$`)
	uneLettre   = regexp.MustCompile(`[a-z]`)
	unChiffre   = regexp.MustCompile(`[0-9]`)
)

// CodeNouveauValide indique si code convient pour une nouvelle clinique :
// de 4 à 12 caractères alphanumériques, avec au moins une lettre et au
// moins un chiffre (par exemple bb2026). Choix de christian le 24/10/2026.
func CodeNouveauValide(code string) bool {
	return codeNouveau.MatchString(code) && uneLettre.MatchString(code) && unChiffre.MatchString(code)
}

// Clinique est une clinique ouverte, avec sa base de données.
type Clinique struct {
	Code string
	Nom  string
	DB   *sql.DB
}

// Registre donne accès aux bases des cliniques d'un dossier de données.
type Registre struct {
	dossier string

	// Preparer, s'il est donné, est appelé sur chaque base à son
	// ouverture (sur le serveur d'une clinique : les déclencheurs de la
	// synchronisation).
	Preparer func(db *sql.DB) error

	mu       sync.Mutex
	ouvertes map[string]*Clinique
}

// NouveauRegistre prépare le dossier de données et renvoie le registre.
func NouveauRegistre(dossierDonnees string) (*Registre, error) {
	dossier := filepath.Join(dossierDonnees, "cliniques")
	if err := os.MkdirAll(dossier, 0o700); err != nil {
		return nil, fmt.Errorf("création du dossier %s : %w", dossier, err)
	}
	return &Registre{dossier: dossier, ouvertes: map[string]*Clinique{}}, nil
}

func (r *Registre) chemin(code string) string {
	return filepath.Join(r.dossier, code+".db")
}

// Codes renvoie les codes des cliniques présentes, triés.
func (r *Registre) Codes() ([]string, error) {
	entrees, err := os.ReadDir(r.dossier)
	if err != nil {
		return nil, err
	}
	var codes []string
	for _, e := range entrees {
		code, ok := strings.CutSuffix(e.Name(), ".db")
		if ok && !e.IsDir() && CodeValide(code) {
			codes = append(codes, code)
		}
	}
	sort.Strings(codes)
	return codes, nil
}

// Ouvrir renvoie la clinique de code donné, ou ErrInconnue.
func (r *Registre) Ouvrir(code string) (*Clinique, error) {
	if !CodeValide(code) {
		return nil, ErrInconnue
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if c, ok := r.ouvertes[code]; ok {
		return c, nil
	}
	if _, err := os.Stat(r.chemin(code)); err != nil {
		return nil, ErrInconnue
	}
	return r.ouvrirFichier(code)
}

// Creer crée une nouvelle clinique et sa base de données.
func (r *Registre) Creer(code, nom string) (*Clinique, error) {
	if !CodeValide(code) {
		return nil, fmt.Errorf("code de clinique invalide : %q", code)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, err := os.Stat(r.chemin(code)); err == nil {
		return nil, fmt.Errorf("la clinique %q existe déjà", code)
	}
	c, err := r.ouvrirFichier(code)
	if err != nil {
		return nil, err
	}
	_, err = c.DB.Exec(`INSERT INTO clinique (code, nom, cree_le) VALUES (?, ?, ?)`,
		code, nom, time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		return nil, err
	}
	c.Nom = nom
	return c, nil
}

// Copie ouvre la base d'une clinique sur le serveur en ligne, en la
// créant vide si besoin : elle se remplit avec ce qu'envoie la clinique.
func (r *Registre) Copie(code string) (*Clinique, error) {
	if !CodeValide(code) {
		return nil, ErrInconnue
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if c, ok := r.ouvertes[code]; ok {
		return c, nil
	}
	return r.ouvrirFichier(code)
}

// Annuler ferme et efface une clinique qui vient d'être créée, quand la
// suite de sa création a échoué. Ne jamais l'utiliser sur une clinique
// qui contient des données.
func (r *Registre) Annuler(code string) error {
	if !CodeValide(code) {
		return ErrInconnue
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if c, ok := r.ouvertes[code]; ok {
		c.DB.Close()
		delete(r.ouvertes, code)
	}
	for _, suffixe := range []string{"", "-wal", "-shm"} {
		if err := os.Remove(r.chemin(code) + suffixe); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

// Desactivee dit si l'administrateur a désactivé la clinique.
func Desactivee(db *sql.DB) (bool, error) {
	var d bool
	err := db.QueryRow(`SELECT desactivee FROM clinique LIMIT 1`).Scan(&d)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return d, err
}

// Desactiver désactive (ou réactive) la clinique : plus personne ne peut
// s'y connecter, mais rien n'est effacé.
func Desactiver(db *sql.DB, desactivee bool) error {
	_, err := db.Exec(`UPDATE clinique SET desactivee = ?`, desactivee)
	return err
}

// Corbeille est le sous-dossier où vont les cliniques supprimées.
const Corbeille = "corbeille"

// Supprimer ferme la base d'une clinique et la range dans la corbeille
// (donnees/cliniques/corbeille/<code>-<date>.db) : elle disparaît de la
// liste, mais son fichier reste là pour rattraper une erreur. Renvoie le
// chemin du fichier rangé.
func (r *Registre) Supprimer(code string) (string, error) {
	if !CodeValide(code) {
		return "", ErrInconnue
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, err := os.Stat(r.chemin(code)); err != nil {
		return "", ErrInconnue
	}
	// Fermer la base écrit le journal -wal dans le fichier principal.
	if c, ok := r.ouvertes[code]; ok {
		c.DB.Close()
		delete(r.ouvertes, code)
	}
	dossier := filepath.Join(r.dossier, Corbeille)
	if err := os.MkdirAll(dossier, 0o700); err != nil {
		return "", err
	}
	destination := filepath.Join(dossier, code+"-"+time.Now().Format("2006-01-02-150405")+".db")
	if err := os.Rename(r.chemin(code), destination); err != nil {
		return "", err
	}
	for _, suffixe := range []string{"-wal", "-shm"} {
		if err := os.Rename(r.chemin(code)+suffixe, destination+suffixe); err != nil && !os.IsNotExist(err) {
			return destination, err
		}
	}
	return destination, nil
}

// ouvrirFichier ouvre (ou crée) le fichier SQLite et le met à jour.
// r.mu doit être verrouillé.
func (r *Registre) ouvrirFichier(code string) (*Clinique, error) {
	db, err := base.Ouvrir(r.chemin(code), migrations)
	if err != nil {
		return nil, fmt.Errorf("clinique %s : %w", code, err)
	}
	if r.Preparer != nil {
		if err := r.Preparer(db); err != nil {
			db.Close()
			return nil, fmt.Errorf("clinique %s : %w", code, err)
		}
	}
	c := &Clinique{Code: code, DB: db}
	// La ligne n'existe pas encore juste après une création.
	_ = db.QueryRow(`SELECT nom FROM clinique LIMIT 1`).Scan(&c.Nom)
	r.ouvertes[code] = c
	return c, nil
}

// Fermer ferme toutes les bases ouvertes.
func (r *Registre) Fermer() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for code, c := range r.ouvertes {
		c.DB.Close()
		delete(r.ouvertes, code)
	}
}
