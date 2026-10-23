package tableur

// Rapport décrit un import : ce qui a été (ou serait, en essai) importé
// et les lignes écartées, avec leur numéro de ligne dans Excel.
type Rapport struct {
	// Essai est vrai quand rien n'a été enregistré (aperçu avant import).
	Essai bool `json:"essai"`
	// Lignes est le nombre de lignes de données du fichier.
	Lignes int `json:"lignes"`
	// Importes est le nombre de lignes importées (ou importables en essai).
	Importes int `json:"importes"`
	// Erreurs, Doublons, Avertissements comptent les remarques.
	Erreurs        int `json:"erreurs"`
	Doublons       int `json:"doublons"`
	Avertissements int `json:"avertissements"`
	// Colonnes reconnues et colonnes ignorées du fichier.
	Colonnes []string `json:"colonnes"`
	Ignorees []string `json:"ignorees"`
	// Remarques sur les lignes, limitées à MaxRemarques.
	Remarques []Remarque `json:"remarques"`
	// Apercu montre les premières lignes importables, telles qu'elles
	// seront enregistrées.
	ApercuTitres []string   `json:"apercuTitres"`
	Apercu       [][]string `json:"apercu"`
	// Details précise le résultat (« Livraison n° 12 », …).
	Details string `json:"details"`
}

// Remarque porte sur une ligne du fichier.
type Remarque struct {
	Ligne   int    `json:"ligne"`
	Genre   string `json:"genre"` // erreur (ligne écartée), doublon (écartée), avertissement (importée)
	Quoi    string `json:"quoi"`  // nom du patient ou du produit
	Message string `json:"message"`
}

// MaxRemarques et MaxApercu limitent la taille du rapport.
const (
	MaxRemarques = 300
	MaxApercu    = 8
)

// Remarquer ajoute une remarque et met à jour les compteurs.
func (r *Rapport) Remarquer(ligne int, genre, quoi, message string) {
	switch genre {
	case "erreur":
		r.Erreurs++
	case "doublon":
		r.Doublons++
	default:
		r.Avertissements++
	}
	if len(r.Remarques) < MaxRemarques {
		r.Remarques = append(r.Remarques, Remarque{ligne, genre, quoi, message})
	}
}

// Montrer ajoute une ligne à l'aperçu.
func (r *Rapport) Montrer(ligne ...string) {
	if len(r.Apercu) < MaxApercu {
		r.Apercu = append(r.Apercu, ligne)
	}
}

// Commencer prépare le rapport d'une table.
func (t *Table) Commencer(essai bool) *Rapport {
	r := &Rapport{Essai: essai, Colonnes: t.Reconnues, Ignorees: t.Ignorees, Remarques: []Remarque{}, Apercu: [][]string{}}
	if r.Ignorees == nil {
		r.Ignorees = []string{}
	}
	return r
}
