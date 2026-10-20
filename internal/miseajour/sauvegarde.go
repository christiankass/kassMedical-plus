package miseajour

import (
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// GarderSauvegardes est le nombre de sauvegardes d'avant mise à jour
// conservées ; les plus anciennes sont effacées.
const GarderSauvegardes = 5

// Sauvegarder copie les bases de données (fermées) dans
// donnees/sauvegardes/avant-n<numero>, avant qu'une nouvelle version ne
// les modifie. En cas de problème, on peut ainsi revenir en arrière.
func Sauvegarder(donnees string, numero int) error {
	dest := filepath.Join(donnees, "sauvegardes", "avant-n"+strconv.Itoa(numero))
	for _, dossier := range []string{"", "cliniques"} {
		fichiers, err := os.ReadDir(filepath.Join(donnees, dossier))
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return err
		}
		for _, f := range fichiers {
			nom := f.Name()
			if f.IsDir() || !(strings.HasSuffix(nom, ".db") || strings.HasSuffix(nom, ".db-wal")) {
				continue
			}
			if err := os.MkdirAll(filepath.Join(dest, dossier), 0o700); err != nil {
				return err
			}
			if err := copier(filepath.Join(donnees, dossier, nom), filepath.Join(dest, dossier, nom)); err != nil {
				return err
			}
		}
	}
	return elaguer(filepath.Join(donnees, "sauvegardes"))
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

// elaguer ne garde que les GarderSauvegardes sauvegardes les plus récentes.
func elaguer(dossier string) error {
	entrees, err := os.ReadDir(dossier)
	if os.IsNotExist(err) {
		return nil // rien à sauvegarder (première installation)
	}
	if err != nil {
		return err
	}
	type sauvegarde struct {
		nom    string
		numero int
	}
	var l []sauvegarde
	for _, e := range entrees {
		if n, err := strconv.Atoi(strings.TrimPrefix(e.Name(), "avant-n")); e.IsDir() && err == nil {
			l = append(l, sauvegarde{e.Name(), n})
		}
	}
	sort.Slice(l, func(i, j int) bool { return l[i].numero > l[j].numero })
	for i := GarderSauvegardes; i < len(l); i++ {
		if err := os.RemoveAll(filepath.Join(dossier, l[i].nom)); err != nil {
			return err
		}
	}
	return nil
}
