package tableur

import (
	"fmt"
	"strings"

	"github.com/christiankass/kassmedical-plus/internal/parametres"
)

// Champ est une colonne attendue dans un fichier importé. Les titres de
// colonne sont reconnus sans tenir compte des majuscules, des accents ni
// de la ponctuation : « Date de naissance », « DATE NAISSANCE » et
// « date_naissance » désignent la même colonne.
type Champ struct {
	Cle         string
	Titre       string   // titre dans le fichier modèle
	Autres      []string // autres titres acceptés
	Obligatoire bool
	Exemple     string // aide affichée à l'écran
}

// Table est un fichier importé dont on a reconnu les colonnes.
type Table struct {
	lignes [][]string
	// Entete est l'indice de la ligne des titres.
	Entete int
	index  map[string]int
	// Ignorees sont les colonnes du fichier que l'import n'utilise pas.
	Ignorees []string
	// Reconnues sont les titres des colonnes utilisées, dans l'ordre du fichier.
	Reconnues []string
}

// normaliser ramène un titre de colonne à des mots simples.
func normaliser(s string) string {
	s = parametres.Cle(s)
	var b strings.Builder
	for _, r := range s {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		} else {
			b.WriteByte(' ')
		}
	}
	mots := strings.Fields(b.String())
	// Les petits mots ne comptent pas : « Date de naissance » = « date naissance ».
	garde := mots[:0]
	for _, m := range mots {
		switch m {
		case "de", "du", "des", "la", "le", "l", "d", "n", "no", "en":
		default:
			garde = append(garde, m)
		}
	}
	return strings.Join(garde, " ")
}

// Organiser cherche la ligne des titres parmi les premières lignes du
// fichier (celle qui reconnaît le plus de colonnes) et vérifie que les
// colonnes obligatoires sont là.
func Organiser(lignes [][]string, champs []Champ) (*Table, error) {
	noms := map[string]string{}
	for _, c := range champs {
		noms[normaliser(c.Titre)] = c.Cle
		for _, a := range c.Autres {
			noms[normaliser(a)] = c.Cle
		}
	}
	meilleure, score := -1, 0
	for i := 0; i < len(lignes) && i < 15; i++ {
		n := 0
		for _, v := range lignes[i] {
			if _, ok := noms[normaliser(v)]; ok {
				n++
			}
		}
		if n > score {
			meilleure, score = i, n
		}
	}
	if meilleure < 0 {
		return nil, fmt.Errorf("Aucune colonne reconnue. La première ligne du fichier doit porter les titres des colonnes, par exemple « %s ». Téléchargez le fichier modèle pour voir les titres attendus.", champs[0].Titre)
	}
	t := &Table{lignes: lignes, Entete: meilleure, index: map[string]int{}}
	for j, v := range lignes[meilleure] {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		cle, ok := noms[normaliser(v)]
		if !ok {
			t.Ignorees = append(t.Ignorees, v)
			continue
		}
		if _, deja := t.index[cle]; deja {
			t.Ignorees = append(t.Ignorees, v+" (en double)")
			continue
		}
		t.index[cle] = j
		t.Reconnues = append(t.Reconnues, v)
	}
	var manquent []string
	for _, c := range champs {
		if _, ok := t.index[c.Cle]; c.Obligatoire && !ok {
			manquent = append(manquent, "« "+c.Titre+" »")
		}
	}
	if len(manquent) > 0 {
		return nil, fmt.Errorf("Il manque la colonne %s. Ajoutez-la ou renommez la colonne correspondante.", strings.Join(manquent, " et la colonne "))
	}
	return t, nil
}

// A dit si le fichier a la colonne.
func (t *Table) A(cle string) bool { _, ok := t.index[cle]; return ok }

// Ligne est une ligne de données, avec son numéro dans Excel.
type Ligne struct {
	Numero int
	t      *Table
	cases  []string
}

// Lignes renvoie les lignes de données non vides, après les titres.
func (t *Table) Lignes() []Ligne {
	var res []Ligne
	for i := t.Entete + 1; i < len(t.lignes); i++ {
		vide := true
		for _, v := range t.lignes[i] {
			if strings.TrimSpace(v) != "" {
				vide = false
				break
			}
		}
		if !vide {
			res = append(res, Ligne{Numero: i + 1, t: t, cases: t.lignes[i]})
		}
	}
	return res
}

// Valeur renvoie le contenu d'une colonne, sans espaces superflus.
func (l Ligne) Valeur(cle string) string {
	j, ok := l.t.index[cle]
	if !ok || j >= len(l.cases) {
		return ""
	}
	return strings.Join(strings.Fields(l.cases[j]), " ")
}

// Modele renvoie la ligne des titres d'un fichier modèle.
func Modele(champs []Champ) []string {
	var titres []string
	for _, c := range champs {
		titres = append(titres, c.Titre)
	}
	return titres
}
