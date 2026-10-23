// Package tableur lit et écrit les fichiers de tableur qu'une clinique
// apporte pour reprendre ses données : classeurs Excel (.xlsx) et
// fichiers CSV. Il ne lit que la première feuille, et renvoie chaque
// cellule comme du texte.
//
// Il n'utilise que la bibliothèque standard : un fichier .xlsx est une
// archive zip de fichiers XML.
package tableur

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// ErrFormat signale un fichier qui n'est ni un classeur Excel ni un CSV.
var ErrFormat = errors.New("Ce fichier n'est pas un classeur Excel (.xlsx) ni un fichier CSV. Dans Excel, choisissez « Enregistrer sous » puis « Classeur Excel (.xlsx) ».")

// MaxLignes limite la taille d'un fichier lu.
const MaxLignes = 50000

// Lire renvoie les lignes de la première feuille du fichier. Les lignes
// entièrement vides sont gardées (vides) pour que les numéros de ligne
// correspondent à ceux d'Excel.
func Lire(contenu []byte) ([][]string, error) {
	if bytes.HasPrefix(contenu, []byte("PK")) {
		return lireXLSX(contenu)
	}
	if bytes.HasPrefix(contenu, []byte{0xD0, 0xCF, 0x11, 0xE0}) {
		return nil, errors.New("C'est un ancien fichier Excel (.xls). Ouvrez-le dans Excel, choisissez « Enregistrer sous » puis « Classeur Excel (.xlsx) », et importez ce nouveau fichier.")
	}
	return lireCSV(contenu)
}

// ---------- CSV ----------

func lireCSV(contenu []byte) ([][]string, error) {
	contenu = bytes.TrimPrefix(contenu, []byte("\xEF\xBB\xBF"))
	if bytes.IndexByte(contenu, 0) >= 0 {
		return nil, ErrFormat
	}
	texte := string(contenu)
	if !utf8.ValidString(texte) {
		// Excel enregistre souvent les CSV en Windows-1252.
		texte = depuisWindows1252(contenu)
	}
	premiere, _, _ := strings.Cut(texte, "\n")
	sep := ','
	if strings.Count(premiere, ";") > strings.Count(premiere, ",") {
		sep = ';'
	} else if strings.Count(premiere, "\t") > strings.Count(premiere, ",") {
		sep = '\t'
	}
	r := csv.NewReader(strings.NewReader(texte))
	r.Comma = sep
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	var lignes [][]string
	for {
		l, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("Le fichier CSV est mal formé : %v", err)
		}
		if len(lignes) >= MaxLignes {
			return nil, trop()
		}
		lignes = append(lignes, l)
	}
	return lignes, nil
}

// windows1252 donne les caractères des octets 0x80 à 0x9F ; les autres
// octets valent leur code Unicode.
var windows1252 = []rune("€\u0081‚ƒ„…†‡ˆ‰Š‹Œ\u008DŽ\u008F\u0090‘’“”•–—˜™š›œ\u009DžŸ")

func depuisWindows1252(b []byte) string {
	var s strings.Builder
	for _, c := range b {
		if c >= 0x80 && c <= 0x9F {
			s.WriteRune(windows1252[c-0x80])
		} else {
			s.WriteRune(rune(c))
		}
	}
	return s.String()
}

func trop() error {
	return fmt.Errorf("Le fichier a plus de %d lignes : découpez-le en plusieurs fichiers.", MaxLignes)
}

// ---------- XLSX ----------

type relation struct {
	ID    string `xml:"Id,attr"`
	Cible string `xml:"Target,attr"`
}

func lireXLSX(contenu []byte) ([][]string, error) {
	z, err := zip.NewReader(bytes.NewReader(contenu), int64(len(contenu)))
	if err != nil {
		return nil, ErrFormat
	}
	fichiers := map[string]*zip.File{}
	for _, f := range z.File {
		fichiers[strings.TrimPrefix(f.Name, "/")] = f
	}
	lire := func(nom string, v any) error {
		f := fichiers[nom]
		if f == nil {
			return errors.New("absent")
		}
		if f.UncompressedSize64 > 200<<20 {
			return errors.New("trop gros")
		}
		r, err := f.Open()
		if err != nil {
			return err
		}
		defer r.Close()
		return xml.NewDecoder(io.LimitReader(r, 200<<20)).Decode(v)
	}

	// La première feuille du classeur, et le fichier qui la contient.
	var classeur struct {
		Feuilles []struct {
			ID string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
		} `xml:"sheets>sheet"`
	}
	if err := lire("xl/workbook.xml", &classeur); err != nil || len(classeur.Feuilles) == 0 {
		return nil, ErrFormat
	}
	var rels struct {
		Relations []relation `xml:"Relationship"`
	}
	cheminFeuille := "xl/worksheets/sheet1.xml"
	if lire("xl/_rels/workbook.xml.rels", &rels) == nil {
		for _, r := range rels.Relations {
			if r.ID == classeur.Feuilles[0].ID {
				if strings.HasPrefix(r.Cible, "/") {
					cheminFeuille = strings.TrimPrefix(r.Cible, "/")
				} else {
					cheminFeuille = path.Join("xl", r.Cible)
				}
			}
		}
	}

	// Les textes partagés : la plupart des cellules texte y renvoient.
	var partages struct {
		Textes []texteRiche `xml:"si"`
	}
	_ = lire("xl/sharedStrings.xml", &partages) // absent si la feuille n'a que des nombres

	var feuille struct {
		Lignes []struct {
			R        int `xml:"r,attr"`
			Cellules []struct {
				Ref    string     `xml:"r,attr"`
				Type   string     `xml:"t,attr"`
				Valeur string     `xml:"v"`
				Inline texteRiche `xml:"is"`
			} `xml:"c"`
		} `xml:"sheetData>row"`
	}
	if err := lire(cheminFeuille, &feuille); err != nil {
		return nil, ErrFormat
	}
	var lignes [][]string
	for _, l := range feuille.Lignes {
		n := l.R
		if n <= 0 {
			n = len(lignes) + 1
		}
		if n > MaxLignes {
			return nil, trop()
		}
		for len(lignes) < n {
			lignes = append(lignes, nil)
		}
		var cells []string
		for _, c := range l.Cellules {
			col := len(cells)
			if c.Ref != "" {
				if k, ok := colonne(c.Ref); ok {
					col = k
				}
			}
			if col > 200 {
				continue
			}
			var v string
			switch c.Type {
			case "s":
				i, err := strconv.Atoi(strings.TrimSpace(c.Valeur))
				if err == nil && i >= 0 && i < len(partages.Textes) {
					v = partages.Textes[i].texte()
				}
			case "inlineStr":
				v = c.Inline.texte()
			case "b":
				v = map[string]string{"1": "VRAI", "0": "FAUX"}[c.Valeur]
			case "e":
				v = ""
			case "str":
				v = c.Valeur
			default:
				v = nombre(c.Valeur)
			}
			for len(cells) <= col {
				cells = append(cells, "")
			}
			cells[col] = v
		}
		lignes[n-1] = cells
	}
	return lignes, nil
}

// texteRiche est un texte de cellule, simple (<t>) ou en morceaux (<r><t>).
type texteRiche struct {
	T        string   `xml:"t"`
	Morceaux []string `xml:"r>t"`
}

func (t texteRiche) texte() string {
	if len(t.Morceaux) > 0 {
		return strings.Join(t.Morceaux, "")
	}
	return t.T
}

// colonne renvoie l'indice (0 pour A) de la colonne d'une référence « BC12 ».
func colonne(ref string) (int, bool) {
	n := 0
	i := 0
	for ; i < len(ref) && ref[i] >= 'A' && ref[i] <= 'Z'; i++ {
		n = n*26 + int(ref[i]-'A'+1)
	}
	return n - 1, i > 0
}

// nombre écrit un nombre d'Excel sans notation scientifique ni « .0 »
// (un téléphone 810000000 reste 810000000).
func nombre(v string) string {
	v = strings.TrimSpace(v)
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return v
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}

// DateExcel convertit un numéro de jour d'Excel (45000 = 15/03/2023) en
// date AAAA-MM-JJ.
func DateExcel(v string) (string, bool) {
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || f < 1 || f > 2958465 {
		return "", false
	}
	// Excel compte depuis le 30/12/1899 (à cause de son faux 29/02/1900).
	d := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC).AddDate(0, 0, int(f))
	return d.Format(time.DateOnly), true
}
