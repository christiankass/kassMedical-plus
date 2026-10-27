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

// Accès du directeur à distance, sur le serveur en ligne : mot de passe
// de la clinique, puis code à 6 chiffres de son téléphone. Les essais
// faux et le secret du téléphone restent ici : la copie de la clinique
// est réécrite à chaque envoi et ne doit rien recevoir du serveur en ligne.

// Bloque dit si les connexions à distance de ce compte sont bloquées après
// trop d'essais faux (mot de passe ou code).
func (p *Plateforme) Bloque(clinique string, id int64, maintenant time.Time) (bool, error) {
	var fin sql.NullString
	err := p.DB.QueryRow(`SELECT bloque_jusqua FROM acces_distance WHERE clinique = ? AND utilisateur_id = ?`,
		clinique, id).Scan(&fin)
	if errors.Is(err, sql.ErrNoRows) || !fin.Valid {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	t, err := time.Parse(time.RFC3339, fin.String)
	return err == nil && maintenant.Before(t), nil
}

// NoterEchec compte un essai faux. Au CodesFauxMax-ième, le compte est
// bloqué pendant BlocageCode et la fonction renvoie vrai.
func (p *Plateforme) NoterEchec(clinique string, id int64, maintenant time.Time) (bool, error) {
	var echecs int
	err := p.DB.QueryRow(`INSERT INTO acces_distance (clinique, utilisateur_id, echecs) VALUES (?, ?, 1)
		ON CONFLICT (clinique, utilisateur_id) DO UPDATE SET echecs = echecs + 1 RETURNING echecs`,
		clinique, id).Scan(&echecs)
	if err != nil || echecs < CodesFauxMax {
		return false, err
	}
	fin := maintenant.Add(BlocageCode).UTC().Format(time.RFC3339)
	_, err = p.DB.Exec(`UPDATE acces_distance SET echecs = 0, bloque_jusqua = ? WHERE clinique = ? AND utilisateur_id = ?`,
		fin, clinique, id)
	return err == nil, err
}

// OuvrirAttenteDistance prépare l'étape du code pour un directeur dont le
// mot de passe vient d'être vérifié.
func (p *Plateforme) OuvrirAttenteDistance(clinique string, u *auth.Utilisateur, maintenant time.Time) (Etape, error) {
	a := &attente{id: u.ID, clinique: clinique, expire: maintenant.Add(DureeAttente)}
	err := p.DB.QueryRow(`SELECT secret FROM acces_distance WHERE clinique = ? AND utilisateur_id = ?`,
		clinique, u.ID).Scan(&a.secret)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return Etape{}, err
	}
	if a.secret == "" {
		a.nouvel = true
		if a.secret, err = totp.NouveauSecret(); err != nil {
			return Etape{}, err
		}
	}
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return Etape{}, err
	}
	e := Etape{Jeton: hex.EncodeToString(b), Configurer: a.nouvel}
	if a.nouvel {
		e.Secret = a.secret
		e.Lien = totp.Lien(a.secret, "kassMedical+ "+clinique, u.Identifiant)
	}
	p.garder(e.Jeton, a, maintenant)
	return e, nil
}

// VerifierAttenteDistance contrôle le code d'un directeur et renvoie le
// code de sa clinique et son numéro de compte.
func (p *Plateforme) VerifierAttenteDistance(jeton, code string, maintenant time.Time) (string, int64, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	a := p.attentes[jeton]
	if a == nil || a.clinique == "" || maintenant.After(a.expire) {
		delete(p.attentes, jeton)
		return "", 0, ErrAttente
	}
	var dernier int64
	err := p.DB.QueryRow(`SELECT dernier_pas FROM acces_distance WHERE clinique = ? AND utilisateur_id = ?`,
		a.clinique, a.id).Scan(&dernier)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", 0, err
	}
	pas, ok := totp.Verifier(a.secret, code, maintenant, dernier)
	if !ok {
		bloque, err := p.NoterEchec(a.clinique, a.id, maintenant)
		switch {
		case err != nil:
			return "", 0, err
		case bloque:
			delete(p.attentes, jeton)
			return a.clinique, a.id, ErrCodeBloque
		}
		return a.clinique, a.id, ErrCode
	}
	delete(p.attentes, jeton)
	_, err = p.DB.Exec(`INSERT INTO acces_distance (clinique, utilisateur_id, secret, dernier_pas, active_le) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (clinique, utilisateur_id) DO UPDATE SET secret = excluded.secret, dernier_pas = excluded.dernier_pas,
			active_le = CASE active_le WHEN '' THEN excluded.active_le ELSE active_le END, echecs = 0, bloque_jusqua = NULL`,
		a.clinique, a.id, a.secret, pas, maintenant.UTC().Format(time.RFC3339))
	if err != nil {
		return "", 0, err
	}
	return a.clinique, a.id, nil
}

// OublierAccesDistance efface le téléphone d'un directeur (perdu ou
// changé) : il sera de nouveau demandé à la prochaine connexion.
func (p *Plateforme) OublierAccesDistance(clinique string, id int64) error {
	_, err := p.DB.Exec(`DELETE FROM acces_distance WHERE clinique = ? AND utilisateur_id = ?`, clinique, id)
	return err
}
