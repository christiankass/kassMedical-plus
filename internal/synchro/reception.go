package synchro

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// Appliquer recopie les lignes d'un paquet dans la base de la clinique
// sur le serveur en ligne. Tout le paquet est recopié, ou rien.
//
// Les clés étrangères sont désactivées pendant la copie : les lignes
// arrivent dans l'ordre de leurs modifications, pas forcément dans
// celui de leurs dépendances. La base de la clinique les respecte déjà.
func Appliquer(ctx context.Context, db *sql.DB, p *Paquet) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `PRAGMA foreign_keys = OFF`); err != nil {
		return err
	}
	defer conn.ExecContext(context.Background(), `PRAGMA foreign_keys = ON`)

	colonnes, err := colonnesDesTables(ctx, conn)
	if err != nil {
		return err
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, l := range p.Lignes {
		cols, ok := colonnes[l.Table]
		if !ok || !Synchronisee(l.Table) {
			continue // table inconnue ici ou jamais recopiée
		}
		if len(l.Colonnes) == 0 {
			if _, err := tx.ExecContext(ctx, fmt.Sprintf(`DELETE FROM %s WHERE rowid = ?`, guillemets(l.Table)), l.ID); err != nil {
				return fmt.Errorf("%s n° %d : %w", l.Table, l.ID, err)
			}
			continue
		}
		if len(l.Colonnes) != len(l.Valeurs) {
			return fmt.Errorf("%s n° %d : ligne mal formée", l.Table, l.ID)
		}
		noms := []string{"rowid"}
		marques := []string{"?"}
		valeurs := []any{l.ID}
		for i, c := range l.Colonnes {
			if !cols[c] {
				continue // colonne inconnue ici
			}
			noms = append(noms, guillemets(c))
			marques = append(marques, "?")
			valeurs = append(valeurs, l.Valeurs[i].V)
		}
		// REPLACE remplace la ligne entière : la copie est exactement
		// celle de la clinique. Les déclencheurs de suppression ne sont
		// pas appelés (le journal d'audit reste donc protégé).
		requete := fmt.Sprintf(`INSERT OR REPLACE INTO %s (%s) VALUES (%s)`,
			guillemets(l.Table), strings.Join(noms, ", "), strings.Join(marques, ", "))
		if _, err := tx.ExecContext(ctx, requete, valeurs...); err != nil {
			return fmt.Errorf("%s n° %d : %w", l.Table, l.ID, err)
		}
	}
	return tx.Commit()
}

// colonnesDesTables renvoie, pour chaque table, l'ensemble de ses colonnes.
func colonnesDesTables(ctx context.Context, conn *sql.Conn) (map[string]map[string]bool, error) {
	rows, err := conn.QueryContext(ctx, `SELECT m.name, p.name FROM sqlite_master m, pragma_table_info(m.name) p WHERE m.type = 'table'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	res := map[string]map[string]bool{}
	for rows.Next() {
		var t, c string
		if err := rows.Scan(&t, &c); err != nil {
			return nil, err
		}
		if res[t] == nil {
			res[t] = map[string]bool{}
		}
		res[t][c] = true
	}
	return res, rows.Err()
}
