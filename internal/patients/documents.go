package patients

import (
	"database/sql"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

// TailleMaxDocument est la taille maximale d'un document joint.
const TailleMaxDocument = 5 << 20

// typesDocument sont les formats acceptés, reconnus d'après le contenu
// du fichier (pas d'après son nom).
var typesDocument = map[string]bool{
	"application/pdf": true, "image/png": true, "image/jpeg": true, "image/webp": true,
}

// Document est un fichier joint au dossier (scan, PDF, photo).
type Document struct {
	ID          int64  `json:"id"`
	NomFichier  string `json:"nomFichier"`
	Type        string `json:"type"`
	Taille      int64  `json:"taille"`
	Description string `json:"description"`
	Actif       bool   `json:"actif"`
	CreeLe      string `json:"creeLe"`
	CreePar     string `json:"creePar"`
}

// AjouterDocument joint un fichier au dossier.
func AjouterDocument(db *sql.DB, patientID int64, nomFichier, description string, contenu []byte, auteur string) (int64, error) {
	if err := existe(db, patientID); err != nil {
		return 0, err
	}
	if len(contenu) == 0 {
		return 0, ErreurSaisie("Le fichier est vide.")
	}
	if len(contenu) > TailleMaxDocument {
		return 0, ErreurSaisie("Le fichier est trop lourd : 5 Mo au maximum.")
	}
	t := http.DetectContentType(contenu)
	if !typesDocument[t] {
		return 0, ErreurSaisie("Seuls les PDF et les images (PNG, JPEG, WebP) peuvent être joints.")
	}
	nomFichier = nettoyerNomFichier(nomFichier)
	description = strings.Join(strings.Fields(description), " ")
	if utf8.RuneCountInString(description) > 200 {
		return 0, ErreurSaisie("La description est trop longue.")
	}
	res, err := db.Exec(`INSERT INTO documents (patient_id, nom_fichier, type, taille, contenu, description, cree_le, cree_par)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, patientID, nomFichier, t, len(contenu), contenu, description,
		horodatage(time.Now()), auteur)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// nettoyerNomFichier garde un nom de fichier lisible et sans danger.
func nettoyerNomFichier(nom string) string {
	nom = filepath.Base(strings.ReplaceAll(nom, `\`, "/"))
	nom = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`"<>:|?*/`, r) {
			return '_'
		}
		return r
	}, nom)
	if nom == "" || nom == "." {
		nom = "document"
	}
	if utf8.RuneCountInString(nom) > 120 {
		nom = string([]rune(nom)[:120])
	}
	return nom
}

// Documents renvoie la liste des documents, les plus récents d'abord.
func Documents(db *sql.DB, patientID int64) ([]Document, error) {
	rows, err := db.Query(`SELECT id, nom_fichier, type, taille, description, actif, cree_le, cree_par
		FROM documents WHERE patient_id = ? ORDER BY actif DESC, id DESC`, patientID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	res := []Document{}
	for rows.Next() {
		var d Document
		if err := rows.Scan(&d.ID, &d.NomFichier, &d.Type, &d.Taille, &d.Description, &d.Actif, &d.CreeLe, &d.CreePar); err != nil {
			return nil, err
		}
		res = append(res, d)
	}
	return res, rows.Err()
}

// ContenuDocument renvoie le document et son contenu.
func ContenuDocument(db *sql.DB, patientID, id int64) (*Document, []byte, error) {
	var (
		d       Document
		contenu []byte
	)
	err := db.QueryRow(`SELECT id, nom_fichier, type, taille, description, actif, cree_le, cree_par, contenu
		FROM documents WHERE id = ? AND patient_id = ?`, id, patientID).
		Scan(&d.ID, &d.NomFichier, &d.Type, &d.Taille, &d.Description, &d.Actif, &d.CreeLe, &d.CreePar, &contenu)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, ErrIntrouvable
	}
	return &d, contenu, err
}

// DefinirDocumentActif retire (ou rétablit) un document joint par erreur.
// Le fichier est gardé.
func DefinirDocumentActif(db *sql.DB, patientID, id int64, actif bool) error {
	res, err := db.Exec(`UPDATE documents SET actif = ? WHERE id = ? AND patient_id = ?`, actif, id, patientID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrIntrouvable
	}
	return nil
}
