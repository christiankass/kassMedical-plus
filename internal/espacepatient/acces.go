// Package espacepatient gère l'espace personnel des patients : leur accès
// (un code donné par la clinique), leurs sessions, et ce qu'ils y voient
// de leur dossier (rendez-vous, résultats validés, ordonnances, factures).
//
// L'espace marche sur le serveur de la clinique et sur le serveur en
// ligne. Le serveur en ligne ne modifie jamais la copie des données : le
// code d'accès se crée donc à la clinique, et seules les sessions et les
// essais de connexion (jamais synchronisés) s'écrivent ailleurs.
package espacepatient

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/christiankass/kassmedical-plus/internal/patients"
)

const (
	// EchecsMax est le nombre de codes faux avant le blocage de l'accès.
	EchecsMax = 5
	// DureeBlocage est la durée du blocage après EchecsMax échecs.
	DureeBlocage = 15 * time.Minute
	// Inactivite est la durée sans activité après laquelle on est déconnecté.
	Inactivite = 30 * time.Minute
	// DureeMax est la durée maximale d'une session.
	DureeMax = 12 * time.Hour
)

var (
	ErrIdentifiants = errors.New("numéro de dossier ou code d'accès incorrect")
	ErrBloque       = errors.New("accès bloqué temporairement après plusieurs échecs")
	ErrSession      = errors.New("session invalide")
	ErrIntrouvable  = errors.New("introuvable")
)

// ErreurSaisie est une erreur à montrer telle quelle.
type ErreurSaisie string

func (e ErreurSaisie) Error() string { return string(e) }

// maintenant est remplacée dans les tests.
var maintenant = time.Now

func horodatage() string { return maintenant().UTC().Format(time.RFC3339) }

// Acces est l'accès d'un patient à son espace, vu par la clinique.
type Acces struct {
	Actif     bool    `json:"actif"`
	CreeLe    string  `json:"creeLe"`
	CreePar   string  `json:"creePar"`
	RetireLe  *string `json:"retireLe"`
	RetirePar string  `json:"retirePar"`
}

// LireAcces renvoie l'accès du patient, ou nil s'il n'en a jamais eu.
func LireAcces(db *sql.DB, patientID int64) (*Acces, error) {
	var a Acces
	err := db.QueryRow(`SELECT actif, cree_le, cree_par, retire_le, retire_par FROM acces_patients WHERE patient_id = ?`, patientID).
		Scan(&a.Actif, &a.CreeLe, &a.CreePar, &a.RetireLe, &a.RetirePar)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// Lettres du code : sans 0, O, 1, I ni L, qu'on confond à la lecture.
const lettresCode = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"

// LongueurCode est le nombre de caractères du code (hors tiret).
const LongueurCode = 8

// nouveauCode tire un code au hasard, écrit « K7M2-QX9P ».
func nouveauCode() (string, error) {
	b := make([]byte, LongueurCode)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	var sb strings.Builder
	for i, x := range b {
		if i == LongueurCode/2 {
			sb.WriteByte('-')
		}
		// 256 n'est pas un multiple de 31 : on rejette les octets du
		// dernier tour incomplet pour que chaque lettre ait la même chance.
		for int(x) >= 256/len(lettresCode)*len(lettresCode) {
			var c [1]byte
			if _, err := rand.Read(c[:]); err != nil {
				return "", err
			}
			x = c[0]
		}
		sb.WriteByte(lettresCode[int(x)%len(lettresCode)])
	}
	return sb.String(), nil
}

// normaliserCode enlève espaces, tirets et points et met en majuscules,
// pour accepter le code (ou le numéro de dossier) tel que le patient le tape.
func normaliserCode(code string) string {
	code = strings.ToUpper(code)
	return strings.Map(func(r rune) rune {
		if r == ' ' || r == '-' || r == '.' {
			return -1
		}
		return r
	}, code)
}

// DonnerCode crée l'accès du patient, ou lui donne un nouveau code. Le
// code n'est montré qu'une fois : seule son empreinte est gardée, et
// l'ancien code ne marche plus.
func DonnerCode(db *sql.DB, patientID int64, auteur string) (string, error) {
	p, err := patients.Lire(db, patientID)
	if errors.Is(err, patients.ErrIntrouvable) {
		return "", ErrIntrouvable
	}
	if err != nil {
		return "", err
	}
	if !p.Actif {
		return "", ErreurSaisie("Ce dossier est désactivé : réactivez-le avant de donner un accès à l'espace patient.")
	}
	code, err := nouveauCode()
	if err != nil {
		return "", err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(normaliserCode(code)), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	_, err = db.Exec(`INSERT INTO acces_patients (patient_id, code_hash, actif, cree_le, cree_par) VALUES (?, ?, 1, ?, ?)
		ON CONFLICT (patient_id) DO UPDATE SET code_hash = excluded.code_hash, actif = 1, cree_le = excluded.cree_le,
			cree_par = excluded.cree_par, retire_le = NULL, retire_par = ''`,
		patientID, string(hash), horodatage(), auteur)
	if err != nil {
		return "", err
	}
	// Les sessions ouvertes avec l'ancien code se ferment (sur ce serveur
	// tout de suite, ailleurs à la prochaine vérification).
	_, err = db.Exec(`DELETE FROM sessions_patients WHERE patient_id = ?`, patientID)
	return code, err
}

// Retirer ferme l'espace du patient.
func Retirer(db *sql.DB, patientID int64, auteur string) error {
	res, err := db.Exec(`UPDATE acces_patients SET actif = 0, retire_le = ?, retire_par = ? WHERE patient_id = ? AND actif = 1`,
		horodatage(), auteur, patientID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErreurSaisie("Ce patient n'a pas d'accès ouvert à l'espace patient.")
	}
	_, err = db.Exec(`DELETE FROM sessions_patients WHERE patient_id = ?`, patientID)
	return err
}

// hashLeurre sert à comparer un code même quand le dossier n'existe pas,
// pour que la durée de réponse ne trahisse pas les numéros.
var hashLeurre, _ = bcrypt.GenerateFromPassword([]byte("LEURRE26"), bcrypt.DefaultCost)

// Authentifier vérifie le numéro de dossier et le code. Le numéro du
// dossier est renvoyé (même en cas d'échec, s'il existe) pour le journal.
func Authentifier(db *sql.DB, numero, code string) (patientID int64, numeroDossier string, err error) {
	// Le patient peut taper le numéro avec ou sans tirets (KM202600412
	// ou km-2026-00412) : on compare sans tirets ni espaces.
	numero = normaliserCode(numero)
	var (
		hash   string
		actif  bool
		bloque sql.NullString
		echecs int
	)
	err = db.QueryRow(`SELECT p.id, p.numero, a.code_hash, a.actif AND p.actif, coalesce(c.echecs, 0), c.bloque_jusqua
		FROM patients p JOIN acces_patients a ON a.patient_id = p.id
		LEFT JOIN connexions_patients c ON c.patient_id = p.id
		WHERE replace(replace(replace(upper(p.numero), '-', ''), ' ', ''), '.', '') = ?`, numero).Scan(&patientID, &numeroDossier, &hash, &actif, &echecs, &bloque)
	if errors.Is(err, sql.ErrNoRows) {
		bcrypt.CompareHashAndPassword(hashLeurre, []byte(code))
		return 0, "", ErrIdentifiants
	}
	if err != nil {
		return 0, "", err
	}
	if bloque.Valid {
		if fin, e := time.Parse(time.RFC3339, bloque.String); e == nil && maintenant().Before(fin) {
			return patientID, numeroDossier, ErrBloque
		}
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(normaliserCode(code))) != nil || !actif {
		echecs++
		var fin any
		if echecs >= EchecsMax {
			fin, echecs = maintenant().Add(DureeBlocage).UTC().Format(time.RFC3339), 0
		}
		if _, err := db.Exec(`INSERT INTO connexions_patients (patient_id, echecs, bloque_jusqua) VALUES (?, ?, ?)
			ON CONFLICT (patient_id) DO UPDATE SET echecs = excluded.echecs, bloque_jusqua = excluded.bloque_jusqua`,
			patientID, echecs, fin); err != nil {
			return 0, "", err
		}
		if fin != nil {
			return patientID, numeroDossier, ErrBloque
		}
		return patientID, numeroDossier, ErrIdentifiants
	}
	_, err = db.Exec(`INSERT INTO connexions_patients (patient_id, echecs, bloque_jusqua, derniere_connexion) VALUES (?, 0, NULL, ?)
		ON CONFLICT (patient_id) DO UPDATE SET echecs = 0, bloque_jusqua = NULL, derniere_connexion = excluded.derniere_connexion`,
		patientID, horodatage())
	return patientID, numeroDossier, err
}

// OuvrirSession crée une session et renvoie son jeton secret. Seule
// l'empreinte du jeton est gardée.
func OuvrirSession(db *sql.DB, patientID int64) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	jeton := base64.RawURLEncoding.EncodeToString(b)
	m := horodatage()
	_, err := db.Exec(`INSERT INTO sessions_patients (jeton_hash, patient_id, cree_le, derniere_activite) VALUES (?, ?, ?, ?)`,
		empreinte(jeton), patientID, m, m)
	return jeton, err
}

// Session vérifie un jeton, prolonge la session et renvoie le patient.
// La session se ferme si l'accès a été retiré ou si un nouveau code a été
// donné depuis son ouverture.
func Session(db *sql.DB, jeton string) (int64, error) {
	var (
		patientID              int64
		creeLe, activ, accesLe string
		actif                  bool
	)
	err := db.QueryRow(`SELECT s.patient_id, s.cree_le, s.derniere_activite, coalesce(a.cree_le, ''),
		coalesce(a.actif AND p.actif, 0)
		FROM sessions_patients s LEFT JOIN acces_patients a ON a.patient_id = s.patient_id
		LEFT JOIN patients p ON p.id = s.patient_id
		WHERE s.jeton_hash = ?`, empreinte(jeton)).Scan(&patientID, &creeLe, &activ, &accesLe, &actif)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrSession
	}
	if err != nil {
		return 0, err
	}
	debut, _ := time.Parse(time.RFC3339, creeLe)
	derniere, _ := time.Parse(time.RFC3339, activ)
	code, _ := time.Parse(time.RFC3339, accesLe)
	if !actif || code.After(debut) || maintenant().Sub(derniere) > Inactivite || maintenant().Sub(debut) > DureeMax {
		FermerSession(db, jeton)
		return 0, ErrSession
	}
	_, err = db.Exec(`UPDATE sessions_patients SET derniere_activite = ? WHERE jeton_hash = ?`, horodatage(), empreinte(jeton))
	return patientID, err
}

// FermerSession supprime une session (déconnexion).
func FermerSession(db *sql.DB, jeton string) error {
	_, err := db.Exec(`DELETE FROM sessions_patients WHERE jeton_hash = ?`, empreinte(jeton))
	return err
}

func empreinte(jeton string) string {
	h := sha256.Sum256([]byte(jeton))
	return hex.EncodeToString(h[:])
}
