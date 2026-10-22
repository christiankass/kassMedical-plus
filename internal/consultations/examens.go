package consultations

import (
	"database/sql"

	"github.com/christiankass/kassmedical-plus/internal/laboratoire"
)

// Examen est un examen que le médecin peut demander.
type Examen struct {
	Code    string `json:"code"`
	Libelle string `json:"libelle"`
	Famille string `json:"famille"`
}

// Catalogue regroupe les examens proposés, par type.
type Catalogue struct {
	Labo     []Examen `json:"labo"`
	Imagerie []Examen `json:"imagerie"`
}

// CatalogueExamens renvoie les examens actifs du catalogue de la
// clinique, que tient le laboratoire. Le médecin peut aussi écrire un
// examen qui n'y figure pas.
func CatalogueExamens(db *sql.DB) (Catalogue, error) {
	c := Catalogue{Labo: []Examen{}, Imagerie: []Examen{}}
	l, err := laboratoire.Catalogue(db, "", false)
	if err != nil {
		return c, err
	}
	for _, e := range l {
		x := Examen{e.Code, e.Libelle, e.Famille}
		if e.Type == "imagerie" {
			c.Imagerie = append(c.Imagerie, x)
		} else {
			c.Labo = append(c.Labo, x)
		}
	}
	return c, nil
}
