package laboratoire

import (
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/christiankass/kassmedical-plus/internal/parametres"
	"github.com/christiankass/kassmedical-plus/internal/patients"
)

// Patient est ce que le laboratoire voit du patient : son identité, pas
// son dossier médical.
type Patient struct {
	ID         int64  `json:"id"`
	Numero     string `json:"numero"`
	NomComplet string `json:"nomComplet"`
	Sexe       string `json:"sexe"`
	Age        int    `json:"age"`
}

// Resultat est une ligne de la fiche de résultats.
type Resultat struct {
	Parametre string `json:"parametre"`
	Valeur    string `json:"valeur"`
	Unite     string `json:"unite"`
	Normale   string `json:"normale"`
	Anormal   string `json:"anormal"` // vide, bas, haut, anormal
}

// Image est une image jointe à un examen d'imagerie.
type Image struct {
	ID         int64  `json:"id"`
	NomFichier string `json:"nomFichier"`
	Type       string `json:"type"`
}

// Rendu est ce que le laboratoire a fait d'un examen demandé.
type Rendu struct {
	AnalyseID   int64      `json:"analyseId"` // 0 : pas encore pris en charge
	Numero      string     `json:"numero"`
	Etat        string     `json:"etat"` // a_prendre, en_cours, a_valider, valide
	Prix        int64      `json:"prix"`
	Resultats   []Resultat `json:"resultats"`
	Commentaire string     `json:"commentaire"` // conclusion, ou compte rendu d'imagerie
	Images      []Image    `json:"images"`
	PrisLe      *string    `json:"prisLe"`
	PrisPar     string     `json:"prisPar"`
	SaisiLe     *string    `json:"saisiLe"`
	SaisiPar    string     `json:"saisiPar"`
	ValideLe    *string    `json:"valideLe"`
	ValidePar   string     `json:"validePar"`
}

// Ligne est un examen d'un bon.
type Ligne struct {
	DemandeID int64  `json:"demandeId"`
	Type      string `json:"type"`
	Code      string `json:"code"`
	Libelle   string `json:"libelle"`
	Famille   string `json:"famille"`
	Note      string `json:"note"` // renseignements du médecin
	Urgent    bool   `json:"urgent"`
	DemandeLe string `json:"demandeLe"`
	Rendu
	// Parametres sont les champs à remplir, tant que le résultat n'est
	// pas validé.
	Parametres []Parametre `json:"parametres"`

	consultationID int64
	examenID       *int64
}

// Bon regroupe les examens d'un même type demandés pendant une
// consultation : un numéro, une étiquette, un prélèvement.
type Bon struct {
	ConsultationID int64   `json:"consultationId"`
	Type           string  `json:"type"`
	Numero         string  `json:"numero"`
	Etat           string  `json:"etat"` // a_prendre, en_cours, a_valider, valide
	Urgent         bool    `json:"urgent"`
	Patient        Patient `json:"patient"`
	Medecin        string  `json:"medecin"`
	DemandeLe      string  `json:"demandeLe"`
	Lignes         []Ligne `json:"lignes"`
}

// Les états d'un examen, dans l'ordre du travail.
var rangEtat = map[string]int{"a_prendre": 0, "en_cours": 1, "a_valider": 2, "valide": 3}

const colonnesLigne = `d.id, d.consultation_id, d.type, d.code, d.libelle, d.famille, d.urgent, d.note, d.demande_le,
	p.id, p.numero, p.nom, p.post_nom, p.prenom, p.sexe, p.date_naissance, u.nom_complet,
	a.id, a.examen_id, a.numero, a.prix, a.etat, a.pris_le, a.pris_par, a.saisi_le, a.saisi_par,
	a.valide_le, a.valide_par, a.commentaire
	FROM demandes_examens d
	JOIN consultations c ON c.id = d.consultation_id
	JOIN patients p ON p.id = d.patient_id
	JOIN utilisateurs u ON u.id = c.medecin_id
	LEFT JOIN analyses a ON a.demande_id = d.id`

// chargerBons lit les examens demandés (non annulés) qui répondent à la
// condition, et les regroupe en bons.
func chargerBons(db *sql.DB, condition string, args ...any) ([]*Bon, error) {
	rows, err := db.Query(`SELECT `+colonnesLigne+` WHERE d.statut = 'demande' AND `+condition+` ORDER BY d.id`, args...)
	if err != nil {
		return nil, err
	}
	var lignes []*Ligne
	patientsDe := map[int64]Patient{}
	medecins := map[int64]string{}
	for rows.Next() {
		var l Ligne
		var p Patient
		var id patients.Identite
		var medecin string
		var analyseID sql.NullInt64
		var numero, etat, prisLe, prisPar, saisiPar, validePar, commentaire sql.NullString
		var prix sql.NullInt64
		if err := rows.Scan(&l.DemandeID, &l.consultationID, &l.Type, &l.Code, &l.Libelle, &l.Famille, &l.Urgent, &l.Note,
			&l.DemandeLe, &p.ID, &p.Numero, &id.Nom, &id.PostNom, &id.Prenom, &p.Sexe, &id.DateNaissance, &medecin,
			&analyseID, &l.examenID, &numero, &prix, &etat, &prisLe, &prisPar, &l.SaisiLe, &saisiPar,
			&l.ValideLe, &validePar, &commentaire); err != nil {
			rows.Close()
			return nil, err
		}
		p.NomComplet = id.NomComplet()
		p.Age = id.Age(maintenant())
		patientsDe[l.consultationID] = p
		medecins[l.consultationID] = medecin
		l.Etat = "a_prendre"
		if analyseID.Valid {
			l.AnalyseID, l.Numero, l.Prix, l.Etat = analyseID.Int64, numero.String, prix.Int64, etat.String
			l.PrisLe, l.PrisPar, l.SaisiPar, l.ValidePar = &prisLe.String, prisPar.String, saisiPar.String, validePar.String
			l.Commentaire = commentaire.String
		}
		l.Resultats, l.Images, l.Parametres = []Resultat{}, []Image{}, []Parametre{}
		lignes = append(lignes, &l)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := completerLignes(db, lignes); err != nil {
		return nil, err
	}

	var bons []*Bon
	index := map[string]*Bon{}
	for _, l := range lignes {
		cle := fmt.Sprint(l.consultationID, l.Type)
		b := index[cle]
		if b == nil {
			b = &Bon{ConsultationID: l.consultationID, Type: l.Type, Etat: "valide", Patient: patientsDe[l.consultationID],
				Medecin: medecins[l.consultationID], DemandeLe: l.DemandeLe}
			index[cle] = b
			bons = append(bons, b)
		}
		if b.Numero == "" {
			b.Numero = l.Numero
		}
		if rangEtat[l.Etat] < rangEtat[b.Etat] {
			b.Etat = l.Etat
		}
		b.Urgent = b.Urgent || l.Urgent
		b.Lignes = append(b.Lignes, *l)
	}
	return bons, nil
}

// completerLignes ajoute les résultats, les images et les champs à
// remplir.
func completerLignes(db *sql.DB, lignes []*Ligne) error {
	if len(lignes) == 0 {
		return nil
	}
	parAnalyse := map[int64]*Ligne{}
	var ids []string
	for _, l := range lignes {
		if l.AnalyseID != 0 {
			parAnalyse[l.AnalyseID] = l
			ids = append(ids, fmt.Sprint(l.AnalyseID))
		}
	}
	if len(ids) > 0 {
		liste := strings.Join(ids, ",")
		rows, err := db.Query(`SELECT analyse_id, parametre, valeur, unite, normale, anormal FROM resultats
			WHERE analyse_id IN (` + liste + `) ORDER BY analyse_id, ordre`)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id int64
			var r Resultat
			if err := rows.Scan(&id, &r.Parametre, &r.Valeur, &r.Unite, &r.Normale, &r.Anormal); err != nil {
				rows.Close()
				return err
			}
			parAnalyse[id].Resultats = append(parAnalyse[id].Resultats, r)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		rows, err = db.Query(`SELECT analyse_id, id, nom_fichier, type FROM documents
			WHERE actif = 1 AND analyse_id IN (` + liste + `) ORDER BY id`)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id int64
			var im Image
			if err := rows.Scan(&id, &im.ID, &im.NomFichier, &im.Type); err != nil {
				rows.Close()
				return err
			}
			parAnalyse[id].Images = append(parAnalyse[id].Images, im)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
	}

	// Champs à remplir : ceux de l'examen du catalogue.
	var params map[int64][]Parametre
	for _, l := range lignes {
		if l.Etat == "valide" || l.Type != "labo" {
			continue
		}
		if params == nil {
			var err error
			if params, err = tousParametres(db); err != nil {
				return err
			}
		}
		id := l.examenID
		if id == nil && l.Code != "" {
			var e int64
			if err := db.QueryRow(`SELECT id FROM examens WHERE type = 'labo' AND code = ?`, l.Code).Scan(&e); err == nil {
				id = &e
			}
		}
		if id != nil {
			l.Parametres = params[*id]
		}
		if len(l.Parametres) == 0 {
			l.Parametres = []Parametre{{Nom: "Résultat", Choix: []string{}}}
		}
	}
	return nil
}

// Tableau est la file de travail du laboratoire ou de l'imagerie.
type Tableau struct {
	Bons      []*Bon         `json:"bons"`
	Compteurs map[string]int `json:"compteurs"` // a_prendre, en_cours, a_valider, valide (aujourd'hui)
}

// debutDuJour renvoie l'horodatage du début de la journée locale.
func debutDuJour() string {
	m := maintenant()
	return time.Date(m.Year(), m.Month(), m.Day(), 0, 0, 0, 0, m.Location()).UTC().Format(time.RFC3339)
}

// LireTableau renvoie les bons d'un type (labo ou imagerie) qui restent
// à traiter, et ceux validés aujourd'hui. Les plus pressés d'abord.
func LireTableau(db *sql.DB, t string) (*Tableau, error) {
	bons, err := chargerBons(db, `d.type = ? AND d.consultation_id IN (
		SELECT d2.consultation_id FROM demandes_examens d2 LEFT JOIN analyses a2 ON a2.demande_id = d2.id
		WHERE d2.statut = 'demande' AND d2.type = ? AND (a2.id IS NULL OR a2.etat != 'valide' OR a2.valide_le >= ?))`,
		t, t, debutDuJour())
	if err != nil {
		return nil, err
	}
	tab := &Tableau{Bons: []*Bon{}, Compteurs: map[string]int{"a_prendre": 0, "en_cours": 0, "a_valider": 0, "valide": 0}}
	for _, b := range bons {
		tab.Compteurs[b.Etat]++
		tab.Bons = append(tab.Bons, b)
	}
	sort.SliceStable(tab.Bons, func(i, j int) bool {
		a, b := tab.Bons[i], tab.Bons[j]
		if a.Etat != b.Etat {
			return rangEtat[a.Etat] < rangEtat[b.Etat]
		}
		if a.Etat == "valide" {
			return a.Numero > b.Numero
		}
		if a.Urgent != b.Urgent {
			return a.Urgent
		}
		return a.DemandeLe < b.DemandeLe
	})
	return tab, nil
}

// LireBon renvoie le bon des examens de type t d'une consultation.
func LireBon(db *sql.DB, consultationID int64, t string) (*Bon, error) {
	bons, err := chargerBons(db, `d.consultation_id = ? AND d.type = ?`, consultationID, t)
	if err != nil {
		return nil, err
	}
	if len(bons) == 0 {
		return nil, ErrIntrouvable
	}
	return bons[0], nil
}

// nouveauNumero donne le numéro suivant de l'année : L26-0001 pour le
// laboratoire, I26-0001 pour l'imagerie, précédés de la marque du site
// s'il en a une (TS1-L26-0001).
func nouveauNumero(tx *sql.Tx, t string) (string, error) {
	prefixe := "L"
	if t == "imagerie" {
		prefixe = "I"
	}
	marque, err := parametres.MarqueSite(tx)
	if err != nil {
		return "", err
	}
	prefixe = parametres.AvecMarque(marque, prefixe+maintenant().Format("06")+"-")
	var n sql.NullInt64
	err = tx.QueryRow(`SELECT max(CAST(substr(numero, ?) AS INTEGER)) FROM analyses WHERE substr(numero, 1, ?) = ?`,
		len(prefixe)+1, len(prefixe), prefixe).Scan(&n)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s%04d", prefixe, n.Int64+1), nil
}

// Prendre prend en charge les examens du bon qui ne le sont pas encore :
// ils reçoivent le numéro du bon (un nouveau s'il n'en a pas) et leur
// prix du catalogue.
func Prendre(db *sql.DB, consultationID int64, t, auteur string) (*Bon, error) {
	b, err := LireBon(db, consultationID, t)
	if err != nil {
		return nil, err
	}
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	numero := b.Numero
	if numero == "" {
		if numero, err = nouveauNumero(tx, t); err != nil {
			return nil, err
		}
	}
	le := horodatage()
	pris := 0
	for _, l := range b.Lignes {
		if l.AnalyseID != 0 {
			continue
		}
		var examenID sql.NullInt64
		var prix int64
		if l.Code != "" {
			err := tx.QueryRow(`SELECT id, prix FROM examens WHERE type = ? AND code = ?`, t, l.Code).Scan(&examenID, &prix)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return nil, err
			}
		}
		// INSERT OR IGNORE : si un collègue vient de le prendre, on le
		// laisse.
		res, err := tx.Exec(`INSERT OR IGNORE INTO analyses (demande_id, examen_id, numero, prix, pris_le, pris_par)
			VALUES (?, ?, ?, ?, ?, ?)`, l.DemandeID, examenID, numero, prix, le, auteur)
		if err != nil {
			return nil, err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			pris++
		}
	}
	if pris == 0 {
		return nil, ErreurSaisie("Ces examens sont déjà pris en charge.")
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return LireBon(db, consultationID, t)
}

// Saisie est ce que le laboratoire écrit pour un examen.
type Saisie struct {
	AnalyseID   int64             `json:"analyseId"`
	Valeurs     map[string]string `json:"valeurs"` // par nom de paramètre
	Commentaire string            `json:"commentaire"`
}

// Enregistrer enregistre les résultats saisis. Avec valider, les examens
// dont le résultat est saisi sont validés : ils partent chez le médecin
// et ne se modifient plus.
func Enregistrer(db *sql.DB, consultationID int64, t string, saisies []Saisie, valider bool, auteur string) (*Bon, error) {
	b, err := LireBon(db, consultationID, t)
	if err != nil {
		return nil, err
	}
	lignes := map[int64]Ligne{}
	for _, l := range b.Lignes {
		if l.AnalyseID != 0 {
			lignes[l.AnalyseID] = l
		}
	}
	type ecriture struct {
		id          int64
		resultats   []Resultat
		commentaire string
	}
	var ecritures []ecriture
	for _, s := range saisies {
		l, ok := lignes[s.AnalyseID]
		if !ok {
			return nil, ErrIntrouvable
		}
		if l.Etat == "valide" {
			return nil, ErreurSaisie("Le résultat « " + l.Libelle + " » est déjà validé : il ne se modifie plus.")
		}
		e := ecriture{id: l.AnalyseID, resultats: []Resultat{}, commentaire: strings.TrimSpace(s.Commentaire)}
		if utf8.RuneCountInString(e.commentaire) > 5000 {
			return nil, ErreurSaisie("Le commentaire de « " + l.Libelle + " » est trop long (5 000 caractères au maximum).")
		}
		for _, p := range l.Parametres {
			v := strings.Join(strings.Fields(s.Valeurs[p.Nom]), " ")
			if v == "" {
				continue
			}
			r, err := lireValeur(p, v)
			if err != nil {
				return nil, err
			}
			e.resultats = append(e.resultats, r)
		}
		ecritures = append(ecritures, e)
	}

	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	le := horodatage()
	for _, e := range ecritures {
		if _, err := tx.Exec(`DELETE FROM resultats WHERE analyse_id = ?`, e.id); err != nil {
			return nil, err
		}
		for i, r := range e.resultats {
			if _, err := tx.Exec(`INSERT INTO resultats (analyse_id, parametre, valeur, unite, normale, anormal, ordre)
				VALUES (?, ?, ?, ?, ?, ?, ?)`, e.id, r.Parametre, r.Valeur, r.Unite, r.Normale, r.Anormal, i+1); err != nil {
				return nil, err
			}
		}
		rempli := len(e.resultats) > 0 || e.commentaire != ""
		etat := "en_cours"
		if rempli {
			etat = "a_valider"
		}
		if _, err := tx.Exec(`UPDATE analyses SET etat = ?, commentaire = ?,
			saisi_le = CASE WHEN ? THEN ? ELSE NULL END, saisi_par = CASE WHEN ? THEN ? ELSE '' END
			WHERE id = ? AND etat != 'valide'`, etat, e.commentaire, rempli, le, rempli, auteur, e.id); err != nil {
			return nil, err
		}
	}
	if valider {
		ids := make([]any, 0, len(lignes))
		marques := []string{}
		for id := range lignes {
			ids = append(ids, id)
			marques = append(marques, "?")
		}
		res, err := tx.Exec(`UPDATE analyses SET etat = 'valide', valide_le = ?, valide_par = ?
			WHERE etat = 'a_valider' AND id IN (`+strings.Join(marques, ",")+`)`, append([]any{le, auteur}, ids...)...)
		if err != nil {
			return nil, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			if t == "imagerie" {
				return nil, ErreurSaisie("Écrivez le compte rendu avant de valider.")
			}
			return nil, ErreurSaisie("Saisissez au moins un résultat avant de valider.")
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return LireBon(db, consultationID, t)
}

// lireValeur contrôle une valeur saisie et dit si elle est anormale.
func lireValeur(p Parametre, v string) (Resultat, error) {
	r := Resultat{Parametre: p.Nom, Valeur: v, Unite: p.Unite, Normale: p.Normale()}
	if utf8.RuneCountInString(v) > 500 {
		return r, ErreurSaisie("Le résultat « " + p.Nom + " » est trop long.")
	}
	switch {
	case len(p.Choix) > 0:
		if !contient(p.Choix, v) {
			return r, ErreurSaisie("Pour « " + p.Nom + " », choisissez une des réponses proposées.")
		}
		if p.Normal != "" && v != p.Normal {
			r.Anormal = "anormal"
		}
	case p.Min != nil || p.Max != nil:
		f, ok := lireNombre(v)
		if !ok {
			return r, ErreurSaisie("Pour « " + p.Nom + " », écrivez un nombre (par exemple 12,5).")
		}
		r.Valeur = Nombre(f)
		if p.Min != nil && f < *p.Min {
			r.Anormal = "bas"
		} else if p.Max != nil && f > *p.Max {
			r.Anormal = "haut"
		}
	}
	return r, nil
}

// ---------- Images d'imagerie ----------

func analyseImagerie(db *sql.DB, analyseID int64) (patientID int64, libelle, numero, etat string, err error) {
	var t string
	err = db.QueryRow(`SELECT d.patient_id, d.libelle, d.type, a.numero, a.etat FROM analyses a
		JOIN demandes_examens d ON d.id = a.demande_id WHERE a.id = ?`, analyseID).Scan(&patientID, &libelle, &t, &numero, &etat)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && t != "imagerie") {
		return 0, "", "", "", ErrIntrouvable
	}
	return
}

// AjouterImage joint une image (ou un PDF) à un examen d'imagerie. Elle
// rejoint aussi les documents du dossier du patient.
func AjouterImage(db *sql.DB, analyseID int64, nomFichier string, contenu []byte, auteur string) (int64, error) {
	patientID, libelle, numero, etat, err := analyseImagerie(db, analyseID)
	if err != nil {
		return 0, err
	}
	if etat == "valide" {
		return 0, ErreurSaisie("Cet examen est validé : on n'y ajoute plus d'image.")
	}
	id, err := patients.AjouterDocument(db, patientID, nomFichier, libelle+" ("+numero+")", contenu, auteur)
	if err != nil {
		return 0, err
	}
	_, err = db.Exec(`UPDATE documents SET analyse_id = ? WHERE id = ?`, analyseID, id)
	return id, err
}

// RetirerImage retire une image ajoutée par erreur, avant la validation.
func RetirerImage(db *sql.DB, analyseID, imageID int64) error {
	patientID, _, _, etat, err := analyseImagerie(db, analyseID)
	if err != nil {
		return err
	}
	if etat == "valide" {
		return ErreurSaisie("Cet examen est validé : ses images restent.")
	}
	if err := imageDe(db, analyseID, imageID); err != nil {
		return err
	}
	return patients.DefinirDocumentActif(db, patientID, imageID, false)
}

// ContenuImage renvoie une image d'un examen d'imagerie.
func ContenuImage(db *sql.DB, analyseID, imageID int64) (*patients.Document, []byte, error) {
	patientID, _, _, _, err := analyseImagerie(db, analyseID)
	if err != nil {
		return nil, nil, err
	}
	if err := imageDe(db, analyseID, imageID); err != nil {
		return nil, nil, err
	}
	return patients.ContenuDocument(db, patientID, imageID)
}

func imageDe(db *sql.DB, analyseID, imageID int64) error {
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM documents WHERE id = ? AND analyse_id = ? AND actif = 1`, imageID, analyseID).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return ErrIntrouvable
	}
	return nil
}

// ---------- Côté médecin ----------

// RendusConsultation renvoie, par demande, ce que le laboratoire en a
// fait. Les résultats n'y sont qu'une fois validés.
func RendusConsultation(db *sql.DB, consultationID int64) (map[int64]Rendu, error) {
	bons, err := chargerBons(db, `d.consultation_id = ?`, consultationID)
	if err != nil {
		return nil, err
	}
	res := map[int64]Rendu{}
	for _, b := range bons {
		for _, l := range b.Lignes {
			res[l.DemandeID] = rendu(l)
		}
	}
	return res, nil
}

// rendu cache ce qui n'est pas encore validé.
func rendu(l Ligne) Rendu {
	r := l.Rendu
	r.Prix = 0
	if r.Etat != "valide" {
		r.Resultats, r.Commentaire, r.Images = []Resultat{}, "", []Image{}
	}
	return r
}

// ResultatPatient est un examen rendu, pour le dossier du patient.
type ResultatPatient struct {
	ConsultationID int64  `json:"consultationId"`
	Type           string `json:"type"`
	Libelle        string `json:"libelle"`
	DemandeLe      string `json:"demandeLe"`
	Medecin        string `json:"medecin"`
	Rendu
}

// ResultatsPatient renvoie les examens validés d'un patient, les plus
// récents d'abord.
func ResultatsPatient(db *sql.DB, patientID int64) ([]ResultatPatient, error) {
	bons, err := chargerBons(db, `d.patient_id = ? AND a.etat = 'valide'`, patientID)
	if err != nil {
		return nil, err
	}
	res := []ResultatPatient{}
	for _, b := range bons {
		for _, l := range b.Lignes {
			res = append(res, ResultatPatient{ConsultationID: b.ConsultationID, Type: l.Type, Libelle: l.Libelle,
				DemandeLe: l.DemandeLe, Medecin: b.Medecin, Rendu: rendu(l)})
		}
	}
	sort.SliceStable(res, func(i, j int) bool { return *res[i].ValideLe > *res[j].ValideLe })
	return res, nil
}

// ImageDuPatient renvoie une image d'un examen d'imagerie validé du
// patient : celui-ci ne voit rien d'autre (espace patient).
func ImageDuPatient(db *sql.DB, patientID, analyseID, imageID int64) (*patients.Document, []byte, error) {
	proprietaire, _, _, etat, err := analyseImagerie(db, analyseID)
	if err != nil {
		return nil, nil, err
	}
	if proprietaire != patientID || etat != "valide" {
		return nil, nil, ErrIntrouvable
	}
	if err := imageDe(db, analyseID, imageID); err != nil {
		return nil, nil, err
	}
	return patients.ContenuDocument(db, patientID, imageID)
}
