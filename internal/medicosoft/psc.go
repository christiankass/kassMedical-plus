// Paquet medicosoft lit une sauvegarde de la base de MedicoSoft (fichier
// .psc fait par Navicat) et en reprend les patients et leur historique
// médical dans une base de clinique kassMedical+.
package medicosoft

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
)

// TailleMax est la taille la plus grande acceptée une fois décompressée.
const TailleMax = 2 << 30

// ErrFichier signale un fichier qui n'est pas une sauvegarde lisible.
var ErrFichier = errors.New("ce fichier n'est pas une sauvegarde MedicoSoft (.psc) lisible")

// Table décrit une table de la sauvegarde.
type Table struct {
	Nom      string
	Colonnes []string
	Lignes   int
	debut    int
	fin      int
}

// Sauvegarde est le contenu d'un fichier .psc, décompressé.
type Sauvegarde struct {
	donnees []byte
	Tables  map[string]*Table
	ordre   []string
}

var colonneDDL = regexp.MustCompile("(?m)^\\s+`([^`]+)`")

// Lire décompresse et vérifie une sauvegarde .psc.
//
// Le format (Navicat) : tout le fichier est compressé (zlib). Une fois
// décompressé, une première fiche (« dummy », à l'octet 512) contient le
// nombre de tables puis une fiche par table : sa taille sur 4 octets, son
// nom, à +196 son nombre de lignes, à +204 la position de ses données, à
// +212 son nombre de colonnes, et l'ordre CREATE TABLE. Les données
// suivent, table après table : chaque valeur est une longueur sur 4
// octets (-1 pour NULL) suivie du texte.
func Lire(contenu []byte) (*Sauvegarde, error) {
	z, err := zlib.NewReader(bytes.NewReader(contenu))
	if err != nil {
		return nil, ErrFichier
	}
	d, err := io.ReadAll(io.LimitReader(z, TailleMax+1))
	if err != nil {
		return nil, ErrFichier
	}
	if len(d) > TailleMax {
		return nil, errors.New("la sauvegarde est trop grande")
	}
	u32 := func(p int) (int, bool) {
		if p < 0 || p+4 > len(d) {
			return 0, false
		}
		return int(binary.LittleEndian.Uint32(d[p:])), true
	}
	const debutSchema = 512
	taille, ok := u32(debutSchema)
	if !ok || nomA(d, debutSchema+4) != "dummy" {
		return nil, ErrFichier
	}
	finSchema := debutSchema + 4 + taille
	nbTables, ok := u32(debutSchema + 4 + 192)
	if !ok || finSchema > len(d) || nbTables > 10000 {
		return nil, ErrFichier
	}
	s := &Sauvegarde{donnees: d, Tables: map[string]*Table{}}
	// Après l'en-tête de la fiche « dummy » viennent des blocs : deux blocs
	// sans nom, puis une fiche par table.
	for p := debutSchema + 4 + 516; p < finSchema && len(s.ordre) < nbTables; {
		n, ok := u32(p)
		if !ok || n <= 0 || p+4+n > finSchema {
			return nil, ErrFichier
		}
		if nom := nomA(d, p+4); nom != "" {
			lignes, _ := u32(p + 196)
			debut, _ := u32(p + 204)
			nbCol, _ := u32(p + 212)
			fiche := d[p+4 : p+4+n]
			i := bytes.Index(fiche, []byte("CREATE TABLE"))
			if i < 0 {
				return nil, ErrFichier
			}
			j := bytes.IndexByte(fiche[i:], 0)
			if j < 0 {
				j = len(fiche) - i
			}
			var cols []string
			for _, m := range colonneDDL.FindAllSubmatch(fiche[i:i+j], -1) {
				cols = append(cols, string(m[1]))
			}
			if len(cols) != nbCol {
				return nil, fmt.Errorf("%w (table %s)", ErrFichier, nom)
			}
			s.Tables[nom] = &Table{Nom: nom, Colonnes: cols, Lignes: lignes, debut: debut}
			s.ordre = append(s.ordre, nom)
		}
		p += 4 + n
	}
	if len(s.ordre) != nbTables {
		return nil, ErrFichier
	}
	// Chaque table doit finir exactement où commence la suivante.
	for k, nom := range s.ordre {
		t := s.Tables[nom]
		fin, err := s.parcourir(t, nil)
		if err != nil {
			return nil, fmt.Errorf("%w (table %s)", ErrFichier, nom)
		}
		t.fin = fin
		if k+1 < len(s.ordre) && fin != s.Tables[s.ordre[k+1]].debut {
			return nil, fmt.Errorf("%w (table %s)", ErrFichier, nom)
		}
	}
	return s, nil
}

// nomA lit un nom de table (lettres, chiffres, _) terminé par un octet nul.
func nomA(d []byte, p int) string {
	if p >= len(d) {
		return ""
	}
	fin := bytes.IndexByte(d[p:min(len(d), p+193)], 0)
	if fin <= 0 {
		return ""
	}
	nom := string(d[p : p+fin])
	for _, r := range nom {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-') {
			return ""
		}
	}
	return nom
}

// Ligne est une ligne d'une table : colonne → valeur. Une valeur NULL est
// absente.
type Ligne map[string]string

// Valeur renvoie la valeur sans les espaces autour.
func (l Ligne) Valeur(col string) string { return strings.TrimSpace(l[col]) }

// Lignes renvoie toutes les lignes d'une table (aucune si elle n'existe
// pas dans la sauvegarde).
func (s *Sauvegarde) Lignes(nom string) []Ligne {
	t := s.Tables[nom]
	if t == nil {
		return nil
	}
	var l []Ligne
	s.parcourir(t, func(x Ligne) { l = append(l, x) })
	return l
}

func (s *Sauvegarde) parcourir(t *Table, f func(Ligne)) (int, error) {
	d, p := s.donnees, t.debut
	for r := 0; r < t.Lignes; r++ {
		var x Ligne
		if f != nil {
			x = make(Ligne, len(t.Colonnes))
		}
		for _, c := range t.Colonnes {
			if p < 0 || p+4 > len(d) {
				return 0, ErrFichier
			}
			n := int(int32(binary.LittleEndian.Uint32(d[p:])))
			p += 4
			if n == -1 {
				continue
			}
			if n < 0 || p+n > len(d) {
				return 0, ErrFichier
			}
			if x != nil {
				x[c] = string(d[p : p+n])
			}
			p += n
		}
		if f != nil {
			f(x)
		}
	}
	return p, nil
}

// Base renvoie le nom de la base MySQL sauvegardée (« medicosoft-v3 »).
func (s *Sauvegarde) Base() string {
	if len(s.donnees) < 512 {
		return ""
	}
	i := bytes.Index(s.donnees[:512], []byte("medicosoft"))
	if i < 0 {
		return ""
	}
	j := bytes.IndexByte(s.donnees[i:512], 0)
	if j < 0 {
		return ""
	}
	return string(s.donnees[i : i+j])
}
