// Package coffre chiffre les copies des bases de données (sauvegardes).
//
// Chaque serveur a sa propre clé secrète, créée au premier besoin dans
// donnees/cle-sauvegardes.txt. Le dossier donnees/sauvegardes peut ainsi
// être copié sur un disque externe : sans la clé, ses fichiers sont
// illisibles.
//
// Un fichier chiffré se termine par « .chiffre ». Il est découpé en
// morceaux de 64 Kio chiffrés en AES-256-GCM ; le numéro de chaque
// morceau et la marque du dernier sont dans le nonce, si bien qu'un
// fichier coupé, réordonné ou modifié est refusé.
package coffre

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Extension est ajoutée au nom des fichiers chiffrés.
const Extension = ".chiffre"

// NomFichierCle est le nom du fichier de la clé, dans le dossier de données.
const NomFichierCle = "cle-sauvegardes.txt"

const (
	tailleCle      = 32
	tailleMorceau  = 64 * 1024
	taillePrefixe  = 7
	signature      = "KMCOFFR1"
	enteteFichier  = len(signature) + taillePrefixe
	maxMorceaux    = 1 << 32
	marqueDernier  = 1
	marqueMorceaux = 0
)

// ErrMauvaiseCle signale un fichier qui ne s'ouvre pas avec cette clé
// (autre clé, ou fichier abîmé).
var ErrMauvaiseCle = errors.New("ce fichier ne s'ouvre pas avec cette clé (autre clé, ou fichier abîmé)")

// ErrCleInvalide signale une clé mal recopiée.
var ErrCleInvalide = errors.New("clé invalide : vérifiez les 52 caractères")

// Cle est une clé de chiffrement des sauvegardes.
type Cle [tailleCle]byte

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// Texte écrit la clé en groupes de 4 caractères, facile à recopier.
func (c Cle) Texte() string {
	s := b32.EncodeToString(c[:])
	var g []string
	for len(s) > 4 {
		g = append(g, s[:4])
		s = s[4:]
	}
	return strings.Join(append(g, s), "-")
}

// LireTexte relit une clé écrite par Texte. Les espaces, tirets et
// minuscules sont acceptés.
func LireTexte(s string) (Cle, error) {
	var c Cle
	s = strings.ToUpper(strings.NewReplacer(" ", "", "-", "", "\t", "", "\r", "", "\n", "").Replace(s))
	b, err := b32.DecodeString(s)
	if err != nil || len(b) != tailleCle {
		return c, ErrCleInvalide
	}
	copy(c[:], b)
	return c, nil
}

// CheminCle renvoie le chemin du fichier de la clé d'un dossier de données.
func CheminCle(donnees string) string { return filepath.Join(donnees, NomFichierCle) }

// Charger lit la clé du dossier de données, ou la crée la première fois.
func Charger(donnees string) (Cle, error) {
	chemin := CheminCle(donnees)
	if b, err := os.ReadFile(chemin); err == nil {
		return LireTexte(premiereLigne(string(b)))
	} else if !os.IsNotExist(err) {
		return Cle{}, err
	}
	var c Cle
	if _, err := rand.Read(c[:]); err != nil {
		return c, err
	}
	if err := os.MkdirAll(donnees, 0o700); err != nil {
		return c, err
	}
	contenu := c.Texte() + "\r\n\r\n" +
		"Clé de secours des sauvegardes kassMedical+.\r\n" +
		"Sans elle, les sauvegardes (dossier sauvegardes) ne peuvent pas être relues.\r\n" +
		"Recopiez-la sur papier et gardez-la en lieu sûr, loin de cet ordinateur.\r\n"
	// O_EXCL : si deux démarrages créent la clé en même temps, un seul gagne.
	f, err := os.OpenFile(chemin, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if os.IsExist(err) {
		return Charger(donnees)
	}
	if err != nil {
		return c, err
	}
	if _, err := f.WriteString(contenu); err != nil {
		f.Close()
		return c, err
	}
	return c, f.Close()
}

func premiereLigne(s string) string {
	s, _, _ = strings.Cut(s, "\n")
	return strings.TrimSpace(s)
}

func (c Cle) aead() cipher.AEAD {
	bloc, _ := aes.NewCipher(c[:])
	a, _ := cipher.NewGCM(bloc)
	return a
}

func nonce(prefixe []byte, numero uint64, dernier bool) []byte {
	n := make([]byte, 12)
	copy(n, prefixe)
	binary.BigEndian.PutUint32(n[taillePrefixe:], uint32(numero))
	if dernier {
		n[11] = marqueDernier
	} else {
		n[11] = marqueMorceaux
	}
	return n
}

// Chiffrer lit src et écrit sa version chiffrée dans dst.
func (c Cle) Chiffrer(dst io.Writer, src io.Reader) error {
	a := c.aead()
	entete := make([]byte, enteteFichier)
	copy(entete, signature)
	prefixe := entete[len(signature):]
	if _, err := rand.Read(prefixe); err != nil {
		return err
	}
	if _, err := dst.Write(entete); err != nil {
		return err
	}
	// On lit un morceau d'avance pour savoir lequel est le dernier.
	courant := make([]byte, tailleMorceau)
	suivant := make([]byte, tailleMorceau)
	n, err := io.ReadFull(src, courant)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return err
	}
	for numero := uint64(0); ; numero++ {
		if numero >= maxMorceaux {
			return errors.New("fichier trop grand")
		}
		m := 0
		if n == tailleMorceau {
			m, err = io.ReadFull(src, suivant)
			if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
				return err
			}
		}
		dernier := m == 0
		sortie := a.Seal(nil, nonce(prefixe, numero, dernier), courant[:n], entete)
		if _, err := dst.Write(sortie); err != nil {
			return err
		}
		if dernier {
			return nil
		}
		courant, suivant, n = suivant, courant, m
	}
}

// Dechiffrer lit src (écrit par Chiffrer) et écrit le contenu d'origine
// dans dst. Elle renvoie ErrMauvaiseCle si la clé ne convient pas.
func (c Cle) Dechiffrer(dst io.Writer, src io.Reader) error {
	a := c.aead()
	entete := make([]byte, enteteFichier)
	if _, err := io.ReadFull(src, entete); err != nil || !bytes.HasPrefix(entete, []byte(signature)) {
		return errors.New("ce n'est pas un fichier chiffré par kassMedical+")
	}
	prefixe := entete[len(signature):]
	taille := tailleMorceau + a.Overhead()
	courant := make([]byte, taille)
	suivant := make([]byte, taille)
	n, err := io.ReadFull(src, courant)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return err
	}
	for numero := uint64(0); ; numero++ {
		m := 0
		if n == taille {
			m, err = io.ReadFull(src, suivant)
			if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
				return err
			}
		}
		dernier := m == 0
		clair, err := a.Open(nil, nonce(prefixe, numero, dernier), courant[:n], entete)
		if err != nil {
			return ErrMauvaiseCle
		}
		if _, err := dst.Write(clair); err != nil {
			return err
		}
		if dernier {
			return nil
		}
		courant, suivant, n = suivant, courant, m
	}
}

// ChiffrerFichier écrit la version chiffrée du fichier de dans vers.
func (c Cle) ChiffrerFichier(de, vers string) error {
	return transformer(de, vers, c.Chiffrer)
}

// DechiffrerFichier écrit dans vers le contenu d'origine du fichier
// chiffré de.
func (c Cle) DechiffrerFichier(de, vers string) error {
	return transformer(de, vers, c.Dechiffrer)
}

func transformer(de, vers string, f func(io.Writer, io.Reader) error) error {
	src, err := os.Open(de)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.OpenFile(vers, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if err := f(dst, src); err != nil {
		dst.Close()
		os.Remove(vers)
		return fmt.Errorf("%s : %w", filepath.Base(de), err)
	}
	return dst.Close()
}
