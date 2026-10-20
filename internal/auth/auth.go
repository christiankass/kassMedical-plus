// Package auth gère les comptes, les mots de passe et les sessions.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"

	"github.com/christiankass/kassmedical-plus/internal/roles"
)

const (
	// LongueurMin est la longueur minimale d'un mot de passe.
	LongueurMin = 8
	// EchecsMax est le nombre d'échecs avant blocage temporaire du compte.
	EchecsMax = 5
	// DureeBlocage est la durée du blocage après EchecsMax échecs.
	DureeBlocage = 5 * time.Minute
	// Inactivite est la durée sans activité après laquelle on est déconnecté.
	Inactivite = 30 * time.Minute
	// DureeMax est la durée maximale d'une session, même active.
	DureeMax = 12 * time.Hour
)

var (
	ErrIdentifiants   = errors.New("identifiant ou mot de passe incorrect")
	ErrBloque         = errors.New("compte bloqué temporairement après plusieurs échecs")
	ErrSession        = errors.New("session invalide")
	ErrSessionExpiree = errors.New("session expirée")
)

// Utilisateur est un compte du personnel (ou d'un patient).
type Utilisateur struct {
	ID          int64      `json:"id"`
	Identifiant string     `json:"identifiant"`
	NomComplet  string     `json:"nomComplet"`
	Role        roles.Role `json:"role"`
}

// VerifierMotDePasse applique la règle de robustesse des mots de passe.
func VerifierMotDePasse(mdp string) error {
	if utf8.RuneCountInString(mdp) < LongueurMin {
		return fmt.Errorf("le mot de passe doit contenir au moins %d caractères", LongueurMin)
	}
	if !strings.ContainsAny(mdp, "0123456789") {
		return errors.New("le mot de passe doit contenir au moins un chiffre")
	}
	return nil
}

// CreerUtilisateur ajoute un compte.
func CreerUtilisateur(db *sql.DB, identifiant, nomComplet string, role roles.Role, mdp string) (int64, error) {
	if !roles.Valide(role) {
		return 0, fmt.Errorf("rôle inconnu : %q", role)
	}
	if err := VerifierMotDePasse(mdp); err != nil {
		return 0, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(mdp), bcrypt.DefaultCost)
	if err != nil {
		return 0, err
	}
	res, err := db.Exec(`INSERT INTO utilisateurs (identifiant, nom_complet, role, mot_de_passe_hash, cree_le)
		VALUES (?, ?, ?, ?, ?)`, identifiant, nomComplet, string(role), string(hash), maintenant())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// hashLeurre sert à comparer un mot de passe même quand l'identifiant
// n'existe pas, pour que la durée de réponse ne trahisse pas les comptes.
var hashLeurre, _ = bcrypt.GenerateFromPassword([]byte("leurre-kassmedical"), bcrypt.DefaultCost)

// Authentifier vérifie l'identifiant et le mot de passe. En cas de
// succès, l'utilisateur est renvoyé. L'utilisateur (si l'identifiant
// existe) est aussi renvoyé en cas d'échec, pour le journal d'audit.
func Authentifier(db *sql.DB, identifiant, mdp string) (*Utilisateur, error) {
	var (
		u      Utilisateur
		hash   string
		actif  bool
		echecs int
		bloque sql.NullString
	)
	err := db.QueryRow(`SELECT id, identifiant, nom_complet, role, mot_de_passe_hash, actif, echecs_connexion, bloque_jusqua
		FROM utilisateurs WHERE identifiant = ?`, identifiant).
		Scan(&u.ID, &u.Identifiant, &u.NomComplet, &u.Role, &hash, &actif, &echecs, &bloque)
	if errors.Is(err, sql.ErrNoRows) {
		bcrypt.CompareHashAndPassword(hashLeurre, []byte(mdp))
		return nil, ErrIdentifiants
	}
	if err != nil {
		return nil, err
	}
	if bloque.Valid {
		if fin, err := time.Parse(time.RFC3339, bloque.String); err == nil && time.Now().Before(fin) {
			return &u, ErrBloque
		}
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(mdp)) != nil || !actif {
		echecs++
		if echecs >= EchecsMax {
			fin := time.Now().Add(DureeBlocage).UTC().Format(time.RFC3339)
			_, err = db.Exec(`UPDATE utilisateurs SET echecs_connexion = 0, bloque_jusqua = ? WHERE id = ?`, fin, u.ID)
			if err != nil {
				return nil, err
			}
			return &u, ErrBloque
		}
		if _, err = db.Exec(`UPDATE utilisateurs SET echecs_connexion = ? WHERE id = ?`, echecs, u.ID); err != nil {
			return nil, err
		}
		return &u, ErrIdentifiants
	}
	_, err = db.Exec(`UPDATE utilisateurs SET echecs_connexion = 0, bloque_jusqua = NULL WHERE id = ?`, u.ID)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// OuvrirSession crée une session et renvoie son jeton secret. Seule
// l'empreinte du jeton est stockée en base.
func OuvrirSession(db *sql.DB, utilisateurID int64) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	jeton := base64.RawURLEncoding.EncodeToString(b)
	m := maintenant()
	_, err := db.Exec(`INSERT INTO sessions (jeton_hash, utilisateur_id, cree_le, derniere_activite) VALUES (?, ?, ?, ?)`,
		empreinte(jeton), utilisateurID, m, m)
	return jeton, err
}

// Session vérifie un jeton, prolonge la session et renvoie l'utilisateur.
func Session(db *sql.DB, jeton string) (*Utilisateur, error) {
	var (
		u             Utilisateur
		creeLe, activ string
		actif         bool
	)
	err := db.QueryRow(`SELECT u.id, u.identifiant, u.nom_complet, u.role, u.actif, s.cree_le, s.derniere_activite
		FROM sessions s JOIN utilisateurs u ON u.id = s.utilisateur_id
		WHERE s.jeton_hash = ?`, empreinte(jeton)).
		Scan(&u.ID, &u.Identifiant, &u.NomComplet, &u.Role, &actif, &creeLe, &activ)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrSession
	}
	if err != nil {
		return nil, err
	}
	debut, _ := time.Parse(time.RFC3339, creeLe)
	derniere, _ := time.Parse(time.RFC3339, activ)
	if !actif || time.Since(derniere) > Inactivite || time.Since(debut) > DureeMax {
		FermerSession(db, jeton)
		return &u, ErrSessionExpiree
	}
	if _, err := db.Exec(`UPDATE sessions SET derniere_activite = ? WHERE jeton_hash = ?`,
		maintenant(), empreinte(jeton)); err != nil {
		return nil, err
	}
	return &u, nil
}

// FermerSession supprime une session (déconnexion).
func FermerSession(db *sql.DB, jeton string) error {
	_, err := db.Exec(`DELETE FROM sessions WHERE jeton_hash = ?`, empreinte(jeton))
	return err
}

func empreinte(jeton string) string {
	h := sha256.Sum256([]byte(jeton))
	return hex.EncodeToString(h[:])
}

func maintenant() string { return time.Now().UTC().Format(time.RFC3339) }
