package plateforme

import (
	"database/sql"
	"errors"
	"strings"
	"time"
)

// Un groupe réunit les sites d'un même propriétaire (par exemple
// « Tshiamala » et « Tshiamala 2 »). Chaque site garde son abonnement,
// sa clé et son serveur ; le groupe paie un seul prix pour tous.

// Groupe est un groupe de cliniques, vu du serveur en ligne.
type Groupe struct {
	ID     int64    `json:"id"`
	Nom    string   `json:"nom"`
	Prix   int64    `json:"prix"`
	Devise string   `json:"devise"`
	CreeLe string   `json:"creeLe"`
	Sites  []string `json:"sites"`
}

// Devises acceptées pour le prix d'un groupe.
var Devises = []string{"USD", "EUR", "CDF", "XAF", "XOF"}

// ErrGroupe signale un groupe inconnu.
var ErrGroupe = errors.New("groupe inconnu")

// ErrNomGroupe signale un nom de groupe déjà pris.
var ErrNomGroupe = errors.New("nom de groupe déjà pris")

// DeviseValide dit si la devise fait partie de Devises.
func DeviseValide(d string) bool {
	for _, v := range Devises {
		if v == d {
			return true
		}
	}
	return false
}

func nomPris(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE")
}

// CreerGroupe enregistre un groupe et renvoie son numéro.
func (p *Plateforme) CreerGroupe(nom string, prix int64, devise string) (int64, error) {
	res, err := p.DB.Exec(`INSERT INTO groupes (nom, prix, devise, cree_le) VALUES (?, ?, ?, ?)`,
		nom, prix, devise, time.Now().UTC().Format(time.RFC3339))
	if nomPris(err) {
		return 0, ErrNomGroupe
	}
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// ModifierGroupe change le nom ou le prix d'un groupe.
func (p *Plateforme) ModifierGroupe(id int64, nom string, prix int64, devise string) error {
	res, err := p.DB.Exec(`UPDATE groupes SET nom = ?, prix = ?, devise = ? WHERE id = ?`, nom, prix, devise, id)
	if nomPris(err) {
		return ErrNomGroupe
	}
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrGroupe
	}
	return nil
}

// SupprimerGroupe efface un groupe ; ses sites redeviennent des
// cliniques seules, avec leur abonnement intact.
func (p *Plateforme) SupprimerGroupe(id int64) error {
	tx, err := p.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE abonnements SET groupe_id = NULL WHERE groupe_id = ?`, id); err != nil {
		return err
	}
	res, err := tx.Exec(`DELETE FROM groupes WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrGroupe
	}
	return tx.Commit()
}

// LireGroupe renvoie un groupe et les codes de ses sites.
func (p *Plateforme) LireGroupe(id int64) (Groupe, error) {
	g := Groupe{Sites: []string{}}
	err := p.DB.QueryRow(`SELECT id, nom, prix, devise, cree_le FROM groupes WHERE id = ?`, id).
		Scan(&g.ID, &g.Nom, &g.Prix, &g.Devise, &g.CreeLe)
	if errors.Is(err, sql.ErrNoRows) {
		return g, ErrGroupe
	}
	if err != nil {
		return g, err
	}
	rows, err := p.DB.Query(`SELECT code FROM abonnements WHERE groupe_id = ? ORDER BY nom`, id)
	if err != nil {
		return g, err
	}
	defer rows.Close()
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return g, err
		}
		g.Sites = append(g.Sites, c)
	}
	return g, rows.Err()
}

// Groupes renvoie tous les groupes, avec les codes de leurs sites.
func (p *Plateforme) Groupes() ([]Groupe, error) {
	rows, err := p.DB.Query(`SELECT id FROM groupes ORDER BY nom`)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	l := []Groupe{}
	for _, id := range ids {
		g, err := p.LireGroupe(id)
		if err != nil {
			return nil, err
		}
		l = append(l, g)
	}
	return l, nil
}

// RangerSite met une clinique dans un groupe, ou l'en sort (groupe nil).
func (p *Plateforme) RangerSite(code string, groupe *int64) error {
	if groupe != nil {
		if _, err := p.LireGroupe(*groupe); err != nil {
			return err
		}
	}
	res, err := p.DB.Exec(`UPDATE abonnements SET groupe_id = ? WHERE code = ?`, groupe, code)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrAbonnement
	}
	return nil
}
