// Package sauvegarde fait la sauvegarde quotidienne des bases de données
// et permet de revenir à l'une d'elles.
//
// Chaque jour, une copie de chaque base est écrite dans
// donnees/sauvegardes/jour-AAAA-MM-JJ. La copie se fait avec VACUUM INTO :
// elle est cohérente même si des postes enregistrent en même temps.
//
// Les copies sont chiffrées avec la clé du serveur (paquet coffre) : le
// dossier des sauvegardes peut être emporté sur un disque externe sans
// que les dossiers des patients soient lisibles.
package sauvegarde

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/coffre"
)

// Garder est le nombre de sauvegardes quotidiennes conservées ; les plus
// anciennes sont effacées.
const Garder = 14

const prefixe = "jour-"

// Base est une base de données à sauvegarder. Fichier est son chemin
// relatif au dossier de données (plateforme.db, cliniques/xxx.db).
type Base struct {
	Fichier string
	DB      *sql.DB
}

// Dossier renvoie le dossier des sauvegardes.
func Dossier(donnees string) string { return filepath.Join(donnees, "sauvegardes") }

// NomDuJour renvoie le nom de la sauvegarde d'un jour.
func NomDuJour(jour time.Time) string { return prefixe + jour.Format("2006-01-02") }

// Faire écrit la sauvegarde du jour, si elle n'existe pas encore. Elle
// renvoie le nom de la sauvegarde et si elle vient d'être faite.
func Faire(donnees string, bases []Base, jour time.Time) (string, bool, error) {
	nom := NomDuJour(jour)
	final := filepath.Join(Dossier(donnees), nom)
	if _, err := os.Stat(final); err == nil {
		return nom, false, nil
	}
	cle, err := coffre.Charger(donnees)
	if err != nil {
		return nom, false, fmt.Errorf("clé des sauvegardes : %w", err)
	}
	// Écrite à côté puis renommée : une sauvegarde interrompue (coupure de
	// courant) n'est jamais prise pour une sauvegarde complète.
	partiel := final + ".en-cours"
	os.RemoveAll(partiel)
	for _, b := range bases {
		vers := filepath.Join(partiel, b.Fichier)
		if err := os.MkdirAll(filepath.Dir(vers), 0o700); err != nil {
			return nom, false, err
		}
		if _, err := b.DB.Exec(`VACUUM INTO ?`, vers); err != nil {
			os.RemoveAll(partiel)
			return nom, false, fmt.Errorf("%s : %w", b.Fichier, err)
		}
		err := cle.ChiffrerFichier(vers, vers+coffre.Extension)
		os.Remove(vers)
		if err != nil {
			os.RemoveAll(partiel)
			return nom, false, err
		}
	}
	if err := os.MkdirAll(partiel, 0o700); err != nil {
		return nom, false, err
	}
	if err := os.Rename(partiel, final); err != nil {
		return nom, false, err
	}
	return nom, true, elaguer(Dossier(donnees))
}

// Liste renvoie les sauvegardes quotidiennes, la plus récente d'abord.
func Liste(donnees string) []string {
	entrees, _ := os.ReadDir(Dossier(donnees))
	var l []string
	for _, e := range entrees {
		if e.IsDir() && strings.HasPrefix(e.Name(), prefixe) && !strings.HasSuffix(e.Name(), ".en-cours") {
			l = append(l, e.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(l)))
	return l
}

func elaguer(dossier string) error {
	l := Liste(filepath.Dir(dossier))
	for i := Garder; i < len(l); i++ {
		if err := os.RemoveAll(filepath.Join(dossier, l[i])); err != nil {
			return err
		}
	}
	return nil
}

// ChaqueJour fait la sauvegarde du jour au démarrage puis vérifie toutes
// les heures, jusqu'à la fin de ctx. bases est rappelée à chaque fois :
// une clinique ajoutée entre-temps est sauvegardée aussi.
func ChaqueJour(ctx context.Context, donnees string, bases func() ([]Base, error), journal func(string)) {
	attente := time.Minute // laisser le serveur démarrer
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(attente):
		}
		attente = time.Hour
		l, err := bases()
		if err == nil {
			var nom string
			var faite bool
			nom, faite, err = Faire(donnees, l, time.Now())
			if faite {
				journal("Sauvegarde du jour faite : " + filepath.Join(Dossier(donnees), nom))
			}
		}
		if err != nil {
			journal("Attention : sauvegarde du jour impossible : " + err.Error())
		}
	}
}

// ErrInconnue signale une sauvegarde qui n'existe pas.
var ErrInconnue = errors.New("sauvegarde inconnue")

// Autres renvoie les copies qui ne sont pas des sauvegardes quotidiennes :
// celles d'avant une mise à jour (avant-n…) et d'avant une restauration.
func Autres(donnees string) []string {
	entrees, _ := os.ReadDir(Dossier(donnees))
	var l []string
	for _, e := range entrees {
		if e.IsDir() && strings.HasPrefix(e.Name(), "avant-") {
			l = append(l, e.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(l)))
	return l
}

// Restaurer remet les bases de la sauvegarde nom à la place des bases
// actuelles. nom est une sauvegarde quotidienne (jour-AAAA-MM-JJ, ou
// seulement la date) ou une copie d'avant (avant-…) ; ses fichiers chiffrés
// sont ouverts avec cle. Le serveur doit être arrêté. Les bases actuelles
// sont d'abord mises de côté, chiffrées, dans
// sauvegardes/avant-restauration-<date et heure> : on peut revenir en
// arrière. Elle renvoie ce dossier.
func Restaurer(donnees, nom string, cle coffre.Cle) (string, error) {
	if !strings.HasPrefix(nom, prefixe) && !strings.HasPrefix(nom, "avant-") {
		nom = prefixe + nom
	}
	source := filepath.Join(Dossier(donnees), nom)
	if strings.ContainsAny(nom, `/\`) || nom == prefixe || nom == "avant-" {
		return "", ErrInconnue
	}
	if st, err := os.Stat(source); err != nil || !st.IsDir() || strings.HasSuffix(nom, ".en-cours") {
		return "", ErrInconnue
	}
	fichiers, err := basesDe(source)
	if err != nil {
		return "", err
	}
	if len(fichiers) == 0 {
		return "", fmt.Errorf("la sauvegarde %s est vide", nom)
	}
	// Tout est d'abord remis en clair à part : avec une mauvaise clé, rien
	// n'est touché.
	clair := filepath.Join(Dossier(donnees), "restauration.en-cours")
	os.RemoveAll(clair)
	defer os.RemoveAll(clair)
	for _, f := range fichiers {
		for _, suffixe := range []string{"", "-wal"} {
			de := filepath.Join(source, f+suffixe)
			vers := filepath.Join(clair, f+suffixe)
			if err := os.MkdirAll(filepath.Dir(vers), 0o700); err != nil {
				return "", err
			}
			if _, err := os.Stat(de + coffre.Extension); err == nil {
				if err := cle.DechiffrerFichier(de+coffre.Extension, vers); err != nil {
					return "", err
				}
			} else if _, err := os.Stat(de); err == nil {
				// Sauvegarde d'avant le chiffrement.
				if err := copier(de, vers); err != nil {
					return "", err
				}
			}
		}
	}
	actuelles, err := basesDe(donnees)
	if err != nil {
		return "", err
	}
	cote := filepath.Join(Dossier(donnees), "avant-restauration-"+time.Now().Format("2006-01-02-150405"))
	for _, f := range actuelles {
		for _, suffixe := range []string{"", "-wal", "-shm"} {
			de := filepath.Join(donnees, f+suffixe)
			if _, err := os.Stat(de); err != nil {
				continue
			}
			if err := os.MkdirAll(filepath.Dir(filepath.Join(cote, f)), 0o700); err != nil {
				return "", err
			}
			if err := cle.ChiffrerFichier(de, filepath.Join(cote, f+suffixe)+coffre.Extension); err != nil {
				return "", err
			}
		}
	}
	// Les bases absentes de la sauvegarde (une clinique créée après) sont
	// retirées aussi : on revient exactement à l'état du jour choisi. Elles
	// restent dans le dossier mis de côté.
	for _, f := range actuelles {
		for _, suffixe := range []string{"", "-wal", "-shm"} {
			if err := os.Remove(filepath.Join(donnees, f+suffixe)); err != nil && !os.IsNotExist(err) {
				return "", err
			}
		}
	}
	for _, f := range fichiers {
		for _, suffixe := range []string{"", "-wal"} {
			de := filepath.Join(clair, f+suffixe)
			if _, err := os.Stat(de); err != nil {
				continue
			}
			vers := filepath.Join(donnees, f+suffixe)
			if err := os.MkdirAll(filepath.Dir(vers), 0o700); err != nil {
				return "", err
			}
			if err := copier(de, vers); err != nil {
				return "", err
			}
		}
	}
	return cote, nil
}

// basesDe renvoie les bases d'un dossier (plateforme.db et
// cliniques/*.db, chiffrées ou non), en chemins relatifs et sans
// l'extension .chiffre.
func basesDe(dossier string) ([]string, error) {
	var l []string
	for _, sous := range []string{"", "cliniques"} {
		entrees, err := os.ReadDir(filepath.Join(dossier, sous))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		vus := map[string]bool{}
		for _, e := range entrees {
			n := strings.TrimSuffix(e.Name(), coffre.Extension)
			if !e.IsDir() && strings.HasSuffix(n, ".db") && !vus[n] {
				vus[n] = true
				l = append(l, filepath.Join(sous, n))
			}
		}
	}
	return l, nil
}

func copier(de, vers string) error {
	src, err := os.Open(de)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.OpenFile(vers, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(dst, src); err != nil {
		dst.Close()
		return err
	}
	return dst.Close()
}
