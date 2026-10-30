package plateforme

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"time"
)

// Sur le serveur en ligne, chaque clinique cliente a un abonnement. Sa
// clé de liaison (« <code>.<secret> ») est donnée une seule fois, à la
// création ; seule son empreinte est gardée.

// Abonnement est une clinique cliente, vue du serveur en ligne.
type Abonnement struct {
	Code            string `json:"code"`
	Nom             string `json:"nom"`
	Suspendue       bool   `json:"suspendue"`
	Motif           string `json:"motif"`
	CreeLe          string `json:"creeLe"`
	DerniereSynchro string `json:"derniereSynchro"`
	EnAttente       int    `json:"enAttente"`
	LignesRecues    int64  `json:"lignesRecues"`
	GroupeID        *int64 `json:"groupeId"`
	// Abonnement payé en ligne (V2, étape 4) : prix par mois, dans sa
	// devise, et dernier jour payé (AAAA-MM-JJ, vide : jamais payé en ligne).
	Prix       int64  `json:"prix"`
	Devise     string `json:"devise"`
	PayeJusqua string `json:"payeJusqua"`
}

// ErrAbonnement signale un abonnement inconnu.
var ErrAbonnement = errors.New("abonnement inconnu")

// ErrCleRefusee signale une clé de liaison fausse.
var ErrCleRefusee = errors.New("clé de liaison refusée")

func empreinteCle(secret string) string {
	h := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(h[:])
}

func nouvelleCle(code string) (cle, empreinte string, err error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	secret := base64.RawURLEncoding.EncodeToString(b)
	return code + "." + secret, empreinteCle(secret), nil
}

// CreerAbonnement enregistre une clinique cliente et renvoie sa clé de liaison.
func (p *Plateforme) CreerAbonnement(code, nom string) (string, error) {
	cle, h, err := nouvelleCle(code)
	if err != nil {
		return "", err
	}
	_, err = p.DB.Exec(`INSERT INTO abonnements (code, nom, cle_hash, cree_le) VALUES (?, ?, ?, ?)`,
		code, nom, h, time.Now().UTC().Format(time.RFC3339))
	return cle, err
}

// NouvelleCle remplace la clé de liaison d'une clinique (clé perdue ou
// volée) : l'ancienne ne marche plus.
func (p *Plateforme) NouvelleCle(code string) (string, error) {
	cle, h, err := nouvelleCle(code)
	if err != nil {
		return "", err
	}
	res, err := p.DB.Exec(`UPDATE abonnements SET cle_hash = ? WHERE code = ?`, h, code)
	if err != nil {
		return "", err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return "", ErrAbonnement
	}
	return cle, nil
}

// Abonnements renvoie les cliniques clientes.
func (p *Plateforme) Abonnements() ([]Abonnement, error) {
	rows, err := p.DB.Query(`SELECT code, nom, suspendue, motif, cree_le, derniere_synchro, en_attente, lignes_recues, groupe_id, prix, devise, paye_jusqua
		FROM abonnements ORDER BY nom`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	l := []Abonnement{}
	for rows.Next() {
		var a Abonnement
		if err := rows.Scan(&a.Code, &a.Nom, &a.Suspendue, &a.Motif, &a.CreeLe, &a.DerniereSynchro, &a.EnAttente, &a.LignesRecues, &a.GroupeID, &a.Prix, &a.Devise, &a.PayeJusqua); err != nil {
			return nil, err
		}
		l = append(l, a)
	}
	return l, rows.Err()
}

// LireAbonnement renvoie l'abonnement d'une clinique.
func (p *Plateforme) LireAbonnement(code string) (Abonnement, error) {
	var a Abonnement
	err := p.DB.QueryRow(`SELECT code, nom, suspendue, motif, cree_le, derniere_synchro, en_attente, lignes_recues, groupe_id, prix, devise, paye_jusqua
		FROM abonnements WHERE code = ?`, code).Scan(&a.Code, &a.Nom, &a.Suspendue, &a.Motif, &a.CreeLe, &a.DerniereSynchro, &a.EnAttente, &a.LignesRecues, &a.GroupeID,
		&a.Prix, &a.Devise, &a.PayeJusqua)
	if errors.Is(err, sql.ErrNoRows) {
		return a, ErrAbonnement
	}
	return a, err
}

// VerifierCle renvoie l'abonnement de la clé de liaison, ou ErrCleRefusee.
func (p *Plateforme) VerifierCle(cle string) (Abonnement, error) {
	code, secret, ok := strings.Cut(cle, ".")
	if !ok {
		return Abonnement{}, ErrCleRefusee
	}
	var h string
	if err := p.DB.QueryRow(`SELECT cle_hash FROM abonnements WHERE code = ?`, code).Scan(&h); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Abonnement{}, ErrCleRefusee
		}
		return Abonnement{}, err
	}
	if subtle.ConstantTimeCompare([]byte(h), []byte(empreinteCle(secret))) != 1 {
		return Abonnement{}, ErrCleRefusee
	}
	return p.LireAbonnement(code)
}

// Suspendre suspend (ou réactive) une clinique.
func (p *Plateforme) Suspendre(code string, suspendue bool, motif string) error {
	if !suspendue {
		motif = ""
	}
	res, err := p.DB.Exec(`UPDATE abonnements SET suspendue = ?, motif = ? WHERE code = ?`, suspendue, motif, code)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrAbonnement
	}
	return nil
}

// NoterReception retient l'arrivée d'un paquet de la clinique.
func (p *Plateforme) NoterReception(code string, lignes, enAttente int) error {
	_, err := p.DB.Exec(`UPDATE abonnements SET derniere_synchro = ?, en_attente = ?, lignes_recues = lignes_recues + ?
		WHERE code = ?`, time.Now().UTC().Format(time.RFC3339), enAttente, lignes, code)
	return err
}
