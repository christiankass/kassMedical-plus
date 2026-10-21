// Package base ouvre les fichiers SQLite de kassMedical+ et applique leurs
// migrations (évolutions successives du schéma).
package base

import (
	"database/sql"
	"fmt"
	"path/filepath"

	_ "modernc.org/sqlite"
)

// Ouvrir ouvre (ou crée) le fichier SQLite et applique les migrations
// qui manquent.
func Ouvrir(chemin string, migrations []string) (*sql.DB, error) {
	// _txlock=immediate : une transaction réserve l'écriture dès son début.
	// Sinon, deux postes qui lisent puis écrivent en même temps se
	// bloquent et SQLite renvoie aussitôt « database is locked », sans
	// attendre busy_timeout. Avec ce réglage, le second attend son tour.
	dsn := "file:" + filepath.ToSlash(chemin) +
		"?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_txlock=immediate"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	if err := Migrer(db, migrations); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// Migrer applique les migrations pas encore appliquées. On ne modifie
// jamais une migration publiée : on en ajoute une nouvelle à la fin.
// PRAGMA user_version retient la dernière appliquée.
func Migrer(db *sql.DB, migrations []string) error {
	var version int
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		return err
	}
	for i := version; i < len(migrations); i++ {
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(migrations[i]); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %d : %w", i+1, err)
		}
		if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, i+1)); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}
