// Package plateforme gère la base de kassMedical+ lui-même, séparée de
// celles des cliniques : les comptes des administrateurs kassMedical+ et
// leur journal d'audit. Aucune donnée de patient n'y est jamais écrite.
package plateforme

import (
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"fmt"
	"math/big"
	"path/filepath"
	"sync"

	"github.com/christiankass/kassmedical-plus/internal/base"
	"github.com/christiankass/kassmedical-plus/internal/roles"
)

// Les tables utilisateurs, sessions et journal_audit ont la même forme
// que dans une base de clinique : les paquets auth et audit s'en servent
// de la même façon.
var migrations = []string{
	// 1 : comptes administrateurs (étape 2)
	`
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

CREATE TRIGGER journal_audit_pas_de_modification BEFORE UPDATE ON journal_audit
BEGIN SELECT RAISE(ABORT, 'le journal d''audit ne peut pas être modifié'); END;
CREATE TRIGGER journal_audit_pas_de_suppression BEFORE DELETE ON journal_audit
BEGIN SELECT RAISE(ABORT, 'le journal d''audit ne peut pas être effacé'); END;
`,
	// 2 : cliniques abonnées, sur le serveur en ligne (étape 6)
	`
CREATE TABLE abonnements (
	code             TEXT PRIMARY KEY,
	nom              TEXT NOT NULL,
	cle_hash         TEXT NOT NULL,
	suspendue        INTEGER NOT NULL DEFAULT 0,
	motif            TEXT NOT NULL DEFAULT '',
	cree_le          TEXT NOT NULL,
	derniere_synchro TEXT NOT NULL DEFAULT '',
	en_attente       INTEGER NOT NULL DEFAULT 0,
	lignes_recues    INTEGER NOT NULL DEFAULT 0
);
`,
	// 3 : double vérification des administrateurs (code à 6 chiffres)
	`
CREATE TABLE deux_facteurs (
	utilisateur_id INTEGER PRIMARY KEY REFERENCES utilisateurs(id),
	secret         TEXT NOT NULL,
	dernier_pas    INTEGER NOT NULL DEFAULT 0,
	active_le      TEXT NOT NULL
);
ALTER TABLE utilisateurs ADD COLUMN echecs_code INTEGER NOT NULL DEFAULT 0;
`,
	// 4 : accès des directeurs à distance (serveur en ligne) : code de
	// leur téléphone et essais faux. Gardé ici, jamais dans la copie de
	// la clinique, que chaque envoi peut réécrire.
	`
CREATE TABLE acces_distance (
	clinique       TEXT NOT NULL,
	utilisateur_id INTEGER NOT NULL,
	secret         TEXT NOT NULL DEFAULT '',
	dernier_pas    INTEGER NOT NULL DEFAULT 0,
	active_le      TEXT NOT NULL DEFAULT '',
	echecs         INTEGER NOT NULL DEFAULT 0,
	bloque_jusqua  TEXT,
	PRIMARY KEY (clinique, utilisateur_id)
);
`,
	// 5 : groupes de cliniques (plusieurs sites d'un même propriétaire),
	// avec un prix d'abonnement pour tout le groupe.
	`
CREATE TABLE groupes (
	id      INTEGER PRIMARY KEY,
	nom     TEXT NOT NULL UNIQUE COLLATE NOCASE,
	prix    INTEGER NOT NULL DEFAULT 0,
	devise  TEXT NOT NULL DEFAULT 'USD',
	cree_le TEXT NOT NULL
);
ALTER TABLE abonnements ADD COLUMN groupe_id INTEGER REFERENCES groupes(id);
`,
	// 6 : heure du dernier changement de mot de passe, comme dans les
	// bases des cliniques (le même code gère les deux sortes de comptes)
	`ALTER TABLE utilisateurs ADD COLUMN mdp_modifie_le TEXT NOT NULL DEFAULT '';`,
	// 7 : abonnement payé en ligne par Mobile Money (V2, étape 4) : prix
	// par mois et date de fin de chaque clinique, compte pawaPay de
	// kassMedical+ et paiements reçus. Les deux tables de paiement ont les
	// mêmes colonnes que dans les bases des cliniques (même code).
	`
ALTER TABLE abonnements ADD COLUMN prix INTEGER NOT NULL DEFAULT 0;
ALTER TABLE abonnements ADD COLUMN devise TEXT NOT NULL DEFAULT 'USD';
ALTER TABLE abonnements ADD COLUMN paye_jusqua TEXT NOT NULL DEFAULT ''; -- AAAA-MM-JJ, dernier jour payé
CREATE TABLE paiement_compte (
	id          INTEGER PRIMARY KEY CHECK (id = 1),
	prestataire TEXT NOT NULL,
	mode        TEXT NOT NULL CHECK (mode IN ('essai', 'reel')),
	jeton       TEXT NOT NULL,
	entreprise  TEXT NOT NULL DEFAULT '',
	operateurs  TEXT NOT NULL DEFAULT '[]',
	verifie_le  TEXT NOT NULL,
	modifie_le  TEXT NOT NULL,
	modifie_par TEXT NOT NULL,
	pays        TEXT NOT NULL DEFAULT 'CD'
);
CREATE TABLE paiements_mobiles (
	id            INTEGER PRIMARY KEY,
	reference     TEXT NOT NULL UNIQUE,
	objet         TEXT NOT NULL CHECK (objet IN ('essai', 'abonnement')),
	mode          TEXT NOT NULL,
	montant       INTEGER NOT NULL CHECK (montant > 0),
	monnaie       TEXT NOT NULL,
	telephone     TEXT NOT NULL,
	operateur     TEXT NOT NULL,
	statut        TEXT NOT NULL CHECK (statut IN ('en_attente', 'paye', 'echoue', 'a_verifier')),
	motif         TEXT NOT NULL DEFAULT '',
	ref_operateur TEXT NOT NULL DEFAULT '',
	cree_le       TEXT NOT NULL,
	cree_par      TEXT NOT NULL,
	termine_le    TEXT,
	facture_id    INTEGER,
	caissier_id   INTEGER,
	valeur        INTEGER NOT NULL DEFAULT 0,
	taux          REAL NOT NULL DEFAULT 1,
	paiement_id   INTEGER,
	clinique      TEXT NOT NULL DEFAULT '',  -- abonnement payé
	mois          INTEGER NOT NULL DEFAULT 0,
	credite_le    TEXT                       -- date de fin repoussée
);
CREATE INDEX paiements_mobiles_clinique ON paiements_mobiles(clinique, cree_le);
CREATE INDEX paiements_mobiles_statut ON paiements_mobiles(statut);
`,
}

// EssaisMax est le nombre de codes d'installation faux acceptés avant
// qu'un nouveau code soit tiré (contre les essais au hasard).
const EssaisMax = 10

// Plateforme est la base de kassMedical+ ouverte.
type Plateforme struct {
	DB *sql.DB

	mu     sync.Mutex
	code   string // code d'installation, vide une fois l'administrateur créé
	essais int
	// Annoncer reçoit chaque nouveau code d'installation, pour l'afficher
	// dans la fenêtre du serveur.
	Annoncer func(code string)

	attentes map[string]*attente // connexions qui attendent le code à 6 chiffres
}

// Ouvrir ouvre (ou crée) donnees/plateforme.db.
func Ouvrir(dossierDonnees string) (*Plateforme, error) {
	db, err := base.Ouvrir(filepath.Join(dossierDonnees, "plateforme.db"), migrations)
	if err != nil {
		return nil, fmt.Errorf("plateforme : %w", err)
	}
	return &Plateforme{DB: db}, nil
}

// Fermer ferme la base.
func (p *Plateforme) Fermer() { p.DB.Close() }

// Installee indique si un administrateur kassMedical+ existe déjà.
func (p *Plateforme) Installee() (bool, error) {
	var n int
	err := p.DB.QueryRow(`SELECT count(*) FROM utilisateurs WHERE role = ?`, string(roles.Administrateur)).Scan(&n)
	return n > 0, err
}

// PreparerInstallation tire un code d'installation s'il n'y a pas encore
// d'administrateur, et l'annonce. Le code n'est jamais écrit sur le disque :
// seule la personne devant la fenêtre du serveur le connaît.
func (p *Plateforme) PreparerInstallation() error {
	ok, err := p.Installee()
	if err != nil || ok {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.nouveauCode()
}

// p.mu doit être verrouillé.
func (p *Plateforme) nouveauCode() error {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return err
	}
	s := fmt.Sprintf("%06d", n.Int64())
	p.code = s[:3] + "-" + s[3:]
	p.essais = 0
	if p.Annoncer != nil {
		p.Annoncer(p.code)
	}
	return nil
}

// VerifierCode compare le code saisi au code d'installation. Après
// EssaisMax erreurs, un nouveau code est tiré et annoncé.
func (p *Plateforme) VerifierCode(saisi string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.code == "" {
		return false
	}
	if subtle.ConstantTimeCompare([]byte(saisi), []byte(p.code)) == 1 {
		return true
	}
	p.essais++
	if p.essais >= EssaisMax {
		p.nouveauCode()
	}
	return false
}

// TerminerInstallation oublie le code une fois l'administrateur créé.
func (p *Plateforme) TerminerInstallation() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.code = ""
}
