package synchro

import (
	"database/sql"
	"encoding/json"

	"github.com/christiankass/kassmedical-plus/internal/parametres"
	"github.com/christiankass/kassmedical-plus/internal/statistiques"
)

// Statistiques du groupe (multi-sites, étape 6). Le serveur en ligne a la
// copie de chaque site : il en calcule les grands chiffres (totaux du
// mois, aucun nom de patient) et les renvoie aux autres sites avec le
// dossier médical. Le directeur d'un site voit ainsi chaque site et le
// total du groupe, même sans internet (chiffres de la dernière réception).

// ChiffresSite est la ligne d'un site dans les statistiques du groupe.
type ChiffresSite struct {
	Code     string               `json:"code"`
	Nom      string               `json:"nom"`
	Marque   string               `json:"marque"`
	Ici      bool                 `json:"ici"`      // le site où l'on est connecté
	CopieDu  string               `json:"copieDu"`  // dernière copie reçue de ce site (vide : chiffres du moment)
	Chiffres *statistiques.Resume `json:"chiffres"` // nil : pas encore reçus pour ce mois
}

// ChiffresGroupe compare les sites d'un groupe sur un mois.
type ChiffresGroupe struct {
	Groupe string               `json:"groupe"` // vide : pas de groupe
	Mois   string               `json:"mois"`
	Sites  []ChiffresSite       `json:"sites"`
	Total  *statistiques.Resume `json:"total"`
}

// Totaliser ajoute le total des sites dont on a les chiffres du mois.
func (g *ChiffresGroupe) Totaliser() {
	l := []*statistiques.Resume{}
	for _, s := range g.Sites {
		if s.Chiffres != nil {
			l = append(l, s.Chiffres)
		}
	}
	g.Total = statistiques.Additionner(g.Mois, l)
}

// ChiffresDuGroupe lit, sur le serveur d'un site, les chiffres du mois
// (AAAA-MM, vide = ce mois-ci) de ce site, calculés à l'instant, et ceux
// reçus des autres sites du groupe.
func ChiffresDuGroupe(db *sql.DB, mois string) (*ChiffresGroupe, error) {
	ici, err := statistiques.Resumer(db, mois)
	if err != nil {
		return nil, err
	}
	g := &ChiffresGroupe{Mois: ici.Mois, Sites: []ChiffresSite{}}
	if err := db.QueryRow(`SELECT groupe FROM synchro_etat WHERE id = 1`).Scan(&g.Groupe); err != nil && err != sql.ErrNoRows {
		return nil, err
	}
	if g.Groupe == "" {
		return g, nil
	}
	s := ChiffresSite{Ici: true, Chiffres: ici}
	db.QueryRow(`SELECT code, nom FROM clinique LIMIT 1`).Scan(&s.Code, &s.Nom)
	s.Marque, _ = parametres.MarqueSite(db)
	g.Sites = append(g.Sites, s)

	rows, err := db.Query(`SELECT code, nom, marque, copie_du, chiffres FROM partage_sites ORDER BY nom`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var s ChiffresSite
		var brut string
		if err := rows.Scan(&s.Code, &s.Nom, &s.Marque, &s.CopieDu, &brut); err != nil {
			return nil, err
		}
		var l []*statistiques.Resume
		if brut != "" {
			json.Unmarshal([]byte(brut), &l) // illisible : chiffres absents
		}
		for _, r := range l {
			if r != nil && r.Mois == g.Mois {
				s.Chiffres = r
			}
		}
		g.Sites = append(g.Sites, s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	g.Totaliser()
	return g, nil
}
