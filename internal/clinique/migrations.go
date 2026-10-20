package clinique

import (
	"database/sql"
	"fmt"
)

// migrations contient les évolutions successives du schéma d'une base de
// clinique. On n'en modifie jamais une déjà publiée : on en ajoute une
// nouvelle à la fin. PRAGMA user_version retient la dernière appliquée.
var migrations = []string{
	// 1 : socle (étape 1)
	`
CREATE TABLE clinique (
	code    TEXT PRIMARY KEY,
	nom     TEXT NOT NULL,
	cree_le TEXT NOT NULL
);

CREATE TABLE utilisateurs (
	id                INTEGER PRIMARY KEY,
	identifiant       TEXT NOT NULL UNIQUE COLLATE NOCASE,
	nom_complet       TEXT NOT NULL,
	role              TEXT NOT NULL,
	mot_de_passe_hash TEXT NOT NULL,
	actif             INTEGER NOT NULL DEFAULT 1,
	echecs_connexion  INTEGER NOT NULL DEFAULT 0,
	bloque_jusqua     TEXT,
	cree_le           TEXT NOT NULL
);

CREATE TABLE sessions (
	jeton_hash        TEXT PRIMARY KEY,
	utilisateur_id    INTEGER NOT NULL REFERENCES utilisateurs(id),
	cree_le           TEXT NOT NULL,
	derniere_activite TEXT NOT NULL
);

CREATE TABLE journal_audit (
	id             INTEGER PRIMARY KEY,
	horodatage     TEXT NOT NULL,
	utilisateur_id INTEGER,
	identifiant    TEXT NOT NULL,
	action         TEXT NOT NULL,
	cible          TEXT NOT NULL DEFAULT '',
	details        TEXT NOT NULL DEFAULT '',
	adresse_ip     TEXT NOT NULL DEFAULT ''
);
CREATE INDEX journal_audit_horodatage ON journal_audit(horodatage);

-- Le journal d'audit ne peut être ni modifié ni effacé.
CREATE TRIGGER journal_audit_pas_de_modification BEFORE UPDATE ON journal_audit
BEGIN SELECT RAISE(ABORT, 'le journal d''audit ne peut pas être modifié'); END;
CREATE TRIGGER journal_audit_pas_de_suppression BEFORE DELETE ON journal_audit
BEGIN SELECT RAISE(ABORT, 'le journal d''audit ne peut pas être effacé'); END;
`,
	// 2 : paramétrage de la clinique (étape 2)
	`
ALTER TABLE clinique ADD COLUMN pays TEXT NOT NULL DEFAULT '';
ALTER TABLE clinique ADD COLUMN monnaie TEXT NOT NULL DEFAULT '';
ALTER TABLE clinique ADD COLUMN monnaie_secondaire TEXT NOT NULL DEFAULT '';
ALTER TABLE clinique ADD COLUMN adresse TEXT NOT NULL DEFAULT '';
ALTER TABLE clinique ADD COLUMN telephone TEXT NOT NULL DEFAULT '';
ALTER TABLE clinique ADD COLUMN logo BLOB;
ALTER TABLE clinique ADD COLUMN logo_type TEXT NOT NULL DEFAULT '';

-- On n'efface jamais une ligne de paramétrage : on la désactive (actif = 0),
-- pour que les anciennes factures et consultations restent lisibles.
CREATE TABLE services (
	id      INTEGER PRIMARY KEY,
	nom     TEXT NOT NULL UNIQUE COLLATE NOCASE,
	actif   INTEGER NOT NULL DEFAULT 1,
	cree_le TEXT NOT NULL
);

CREATE TABLE salles (
	id         INTEGER PRIMARY KEY,
	nom        TEXT NOT NULL UNIQUE COLLATE NOCASE,
	service_id INTEGER REFERENCES services(id),
	actif      INTEGER NOT NULL DEFAULT 1,
	cree_le    TEXT NOT NULL
);

-- Prix en unités de la monnaie principale de la clinique (sans centimes).
CREATE TABLE types_consultation (
	id         INTEGER PRIMARY KEY,
	nom        TEXT NOT NULL UNIQUE COLLATE NOCASE,
	service_id INTEGER REFERENCES services(id),
	prix       INTEGER NOT NULL CHECK (prix >= 0),
	actif      INTEGER NOT NULL DEFAULT 1,
	cree_le    TEXT NOT NULL
);

-- Organismes qui prennent en charge des patients conventionnés.
CREATE TABLE organismes (
	id                   INTEGER PRIMARY KEY,
	nom                  TEXT NOT NULL UNIQUE COLLATE NOCASE,
	type                 TEXT NOT NULL CHECK (type IN ('entreprise', 'mutuelle', 'autre')),
	telephone            TEXT NOT NULL DEFAULT '',
	adresse              TEXT NOT NULL DEFAULT '',
	taux_prise_en_charge INTEGER NOT NULL DEFAULT 100 CHECK (taux_prise_en_charge BETWEEN 0 AND 100),
	actif                INTEGER NOT NULL DEFAULT 1,
	cree_le              TEXT NOT NULL
);
`,
}

func migrer(db *sql.DB) error {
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
