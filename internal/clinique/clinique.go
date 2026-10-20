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

// CodeValide indique si code peut servir de code de clinique.
func CodeValide(code string) bool { return codeValide.MatchString(code) }

// Clinique est une clinique ouverte, avec sa base de données.
type Clinique struct {
	Code string
	Nom  string
	DB   *sql.DB
}

// Registre donne accès aux bases des cliniques d'un dossier de données.
type Registre struct {
	dossier string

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

// ouvrirFichier ouvre (ou crée) le fichier SQLite et le met à jour.
// r.mu doit être verrouillé.
func (r *Registre) ouvrirFichier(code string) (*Clinique, error) {
	db, err := base.Ouvrir(r.chemin(code), migrations)
	if err != nil {
		return nil, fmt.Errorf("clinique %s : %w", code, err)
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
