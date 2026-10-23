package tableur

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"strings"
	"unicode/utf8"
)

// Ecrire fabrique un classeur Excel d'une feuille : la première ligne
// (les titres) est en gras et reste visible quand on fait défiler.
// Toutes les cellules sont du texte, pour qu'Excel ne transforme ni les
// téléphones ni les dates.
func Ecrire(feuille string, lignes [][]string) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	ajouter := func(nom, contenu string) {
		w, _ := z.Create(nom)
		w.Write([]byte(xml.Header + contenu))
	}
	ajouter("[Content_Types].xml", `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">`+
		`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>`+
		`<Default Extension="xml" ContentType="application/xml"/>`+
		`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>`+
		`<Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`+
		`<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>`+
		`</Types>`)
	ajouter("_rels/.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`+
		`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>`+
		`</Relationships>`)
	ajouter("xl/workbook.xml", `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" `+
		`xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">`+
		`<sheets><sheet name="`+echapper(feuille)+`" sheetId="1" r:id="rId1"/></sheets></workbook>`)
	ajouter("xl/_rels/workbook.xml.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`+
		`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>`+
		`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>`+
		`</Relationships>`)
	// Style 1 : texte (@) ; style 2 : texte en gras sur fond bleu clair.
	ajouter("xl/styles.xml", `<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">`+
		`<fonts count="2"><font><sz val="11"/><name val="Calibri"/></font><font><b/><sz val="11"/><name val="Calibri"/></font></fonts>`+
		`<fills count="3"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill>`+
		`<fill><patternFill patternType="solid"><fgColor rgb="FFDCEAF7"/></patternFill></fill></fills>`+
		`<borders count="1"><border/></borders>`+
		`<cellStyleXfs count="1"><xf/></cellStyleXfs>`+
		`<cellXfs count="3"><xf/><xf numFmtId="49" applyNumberFormat="1"/>`+
		`<xf numFmtId="49" fontId="1" fillId="2" applyNumberFormat="1" applyFont="1" applyFill="1"/></cellXfs>`+
		`</styleSheet>`)

	var f strings.Builder
	f.WriteString(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">`)
	f.WriteString(`<sheetViews><sheetView workbookViewId="0"><pane ySplit="1" topLeftCell="A2" activePane="bottomLeft" state="frozen"/></sheetView></sheetViews>`)
	if len(lignes) > 0 {
		f.WriteString(`<cols>`)
		for i := range lignes[0] {
			large := 10
			for _, l := range lignes {
				if i < len(l) {
					large = max(large, utf8.RuneCountInString(l[i])+2)
				}
			}
			fmt.Fprintf(&f, `<col min="%d" max="%d" width="%d" style="1" customWidth="1"/>`, i+1, i+1, min(large, 45))
		}
		f.WriteString(`</cols>`)
	}
	f.WriteString(`<sheetData>`)
	for n, l := range lignes {
		fmt.Fprintf(&f, `<row r="%d">`, n+1)
		style := 1
		if n == 0 {
			style = 2
		}
		for i, v := range l {
			fmt.Fprintf(&f, `<c r="%s%d" t="inlineStr" s="%d"><is><t xml:space="preserve">%s</t></is></c>`,
				nomColonne(i), n+1, style, echapper(v))
		}
		f.WriteString(`</row>`)
	}
	f.WriteString(`</sheetData></worksheet>`)
	ajouter("xl/worksheets/sheet1.xml", f.String())
	z.Close()
	return b.Bytes()
}

func nomColonne(i int) string {
	s := ""
	for i++; i > 0; i = (i - 1) / 26 {
		s = string(rune('A'+(i-1)%26)) + s
	}
	return s
}

func echapper(s string) string {
	var b strings.Builder
	xml.EscapeText(&b, []byte(s))
	return b.String()
}
