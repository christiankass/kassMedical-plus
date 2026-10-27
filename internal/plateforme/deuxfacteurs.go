package plateforme

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/auth"
	"github.com/christiankass/kassmedical-plus/internal/totp"
)

// Double vérification de l'espace administrateur : après le mot de passe,
// il faut le code à 6 chiffres affiché par une appli sur le téléphone.
// Entre les deux étapes, la connexion « attend » : rien n'est ouvert tant
// que le code n'est pas bon.

const (
	// DureeAttente est le temps laissé pour taper le code.
	DureeAttente = 5 * time.Minute
	// CodesFauxMax est le nombre de codes faux avant blocage du compte.
	CodesFauxMax = 5
	// BlocageCode est la durée du blocage après CodesFauxMax codes faux.
	BlocageCode = 15 * time.Minute
)

var (
	// ErrAttente : l'étape du code a expiré ou n'existe pas.
	ErrAttente = errors.New("connexion expirée, recommencez depuis le mot de passe")
	// ErrCode : le code saisi est faux.
	ErrCode = errors.New("code incorrect")
	// ErrCodeBloque : trop de codes faux, le compte est bloqué.
	ErrCodeBloque = errors.New("trop de codes faux, compte bloqué")
)

type attente struct {
	id       int64
	clinique string // directeur d'une clinique (accès à distance) ; vide pour un administrateur
	secret   string
	nouvel   bool // première configuration : le secret n'est pas encore enregistré
	expire   time.Time
}

// Etape est ce que la page reçoit après un mot de passe juste.
type Etape struct {
	Jeton string `json:"jeton"`
	// Configurer est vrai la première fois : la page montre le code QR
	// à photographier avec l'appli.
	Configurer bool   `json:"configurer"`
	Secret     string `json:"secret,omitempty"`
	Lien       string `json:"lien,omitempty"`
}

// OuvrirAttente prépare l'étape du code pour un administrateur dont le mot
// de passe vient d'être vérifié.
func (p *Plateforme) OuvrirAttente(u *auth.Utilisateur, maintenant time.Time) (Etape, error) {
	a := &attente{id: u.ID, expire: maintenant.Add(DureeAttente)}
	err := p.DB.QueryRow(`SELECT secret FROM deux_facteurs WHERE utilisateur_id = ?`, u.ID).Scan(&a.secret)
	if errors.Is(err, sql.ErrNoRows) {
		a.nouvel = true
		if a.secret, err = totp.NouveauSecret(); err != nil {
			return Etape{}, err
		}
	} else if err != nil {
		return Etape{}, err
	}
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return Etape{}, err
	}
	e := Etape{Jeton: hex.EncodeToString(b), Configurer: a.nouvel}
	if a.nouvel {
		e.Secret = a.secret
		e.Lien = totp.Lien(a.secret, "kassMedical+", u.Identifiant)
	}
	p.garder(e.Jeton, a, maintenant)
	return e, nil
}

// garder met une connexion en attente du code, et oublie les attentes
// expirées.
func (p *Plateforme) garder(jeton string, a *attente, maintenant time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.attentes == nil {
		p.attentes = map[string]*attente{}
	}
	for j, x := range p.attentes {
		if maintenant.After(x.expire) {
			delete(p.attentes, j)
		}
	}
	p.attentes[jeton] = a
}

// VerifierAttente contrôle le code. S'il est bon, l'attente est close et
// l'identifiant de l'administrateur est rendu ; la première fois, la
// double vérification est enregistrée.
func (p *Plateforme) VerifierAttente(jeton, code string, maintenant time.Time) (int64, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	a := p.attentes[jeton]
	if a == nil || a.clinique != "" || maintenant.After(a.expire) {
		delete(p.attentes, jeton)
		return 0, ErrAttente
	}
	var dernier int64
	if !a.nouvel {
		if err := p.DB.QueryRow(`SELECT dernier_pas FROM deux_facteurs WHERE utilisateur_id = ?`, a.id).Scan(&dernier); err != nil {
			return 0, err
		}
	}
	pas, ok := totp.Verifier(a.secret, code, maintenant, dernier)
	if !ok {
		var echecs int
		if err := p.DB.QueryRow(`UPDATE utilisateurs SET echecs_code = echecs_code + 1 WHERE id = ? RETURNING echecs_code`,
			a.id).Scan(&echecs); err != nil {
			return 0, err
		}
		if echecs < CodesFauxMax {
			return a.id, ErrCode
		}
		// Le blocage passe par la colonne que lit auth.Authentifier :
		// même le mot de passe est refusé pendant ce temps.
		fin := maintenant.Add(BlocageCode).UTC().Format(time.RFC3339)
		if _, err := p.DB.Exec(`UPDATE utilisateurs SET echecs_code = 0, bloque_jusqua = ? WHERE id = ?`, fin, a.id); err != nil {
			return 0, err
		}
		delete(p.attentes, jeton)
		return a.id, ErrCodeBloque
	}
	delete(p.attentes, jeton)
	quand := maintenant.UTC().Format(time.RFC3339)
	if _, err := p.DB.Exec(`INSERT INTO deux_facteurs (utilisateur_id, secret, dernier_pas, active_le) VALUES (?, ?, ?, ?)
		ON CONFLICT (utilisateur_id) DO UPDATE SET dernier_pas = excluded.dernier_pas`,
		a.id, a.secret, pas, quand); err != nil {
		return 0, err
	}
	if _, err := p.DB.Exec(`UPDATE utilisateurs SET echecs_code = 0 WHERE id = ?`, a.id); err != nil {
		return 0, err
	}
	return a.id, nil
}

// OublierDeuxFacteurs efface la double vérification d'un administrateur
// (téléphone perdu) : elle sera reconfigurée à sa prochaine connexion.
func (p *Plateforme) OublierDeuxFacteurs(id int64) error {
	_, err := p.DB.Exec(`DELETE FROM deux_facteurs WHERE utilisateur_id = ?`, id)
	return err
}
