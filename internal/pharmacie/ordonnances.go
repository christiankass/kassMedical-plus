package pharmacie

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/christiankass/kassmedical-plus/internal/patients"
)

// ErrPasAuteur signale qu'un médecin veut modifier l'ordonnance d'une
// consultation qui n'est pas la sienne.
var ErrPasAuteur = errors.New("pas l'auteur")

// MaxLignes est le nombre maximal de lignes d'une ordonnance.
const MaxLignes = 30

// Patient résume le patient d'une ordonnance (sans aucune donnée
// médicale : le pharmacien voit le nom, pas le diagnostic).
type Patient struct {
	ID         int64  `json:"id"`
	Numero     string `json:"numero"`
	NomComplet string `json:"nomComplet"`
	Sexe       string `json:"sexe"`
	Age        int    `json:"age"`
}

// LigneOrdonnance est un médicament prescrit.
type LigneOrdonnance struct {
	ID        int64  `json:"id"`
	ProduitID *int64 `json:"produitId"` // vide : hors catalogue
	Libelle   string `json:"libelle"`
	Posologie string `json:"posologie"` // « 1 comprimé 3 fois par jour »
	Voie      string `json:"voie"`
	Duree     string `json:"duree"`
	Quantite  int64  `json:"quantite"` // à délivrer, en unité de vente
	// Remplis par la pharmacie.
	QuantiteDelivree int64 `json:"quantiteDelivree"`
	PrixUnitaire     int64 `json:"prixUnitaire"`
	// Informations du catalogue, pour l'affichage.
	Unite     string `json:"unite"`
	Stock     int64  `json:"stock"`
	PrixVente int64  `json:"prixVente"`
}

// Ordonnance est l'ordonnance d'une consultation.
type Ordonnance struct {
	ID             int64             `json:"id"`
	ConsultationID int64             `json:"consultationId"`
	Patient        Patient           `json:"patient"`
	MedecinID      int64             `json:"medecinId"`
	Medecin        string            `json:"medecin"`
	Statut         string            `json:"statut"` // redaction, a_delivrer, delivree, partielle, non_delivree, hors_pharmacie
	CreeLe         string            `json:"creeLe"`
	EmiseLe        *string           `json:"emiseLe"`
	DelivreeLe     *string           `json:"delivreeLe"`
	DelivreePar    string            `json:"delivreePar"`
	Remarques      string            `json:"remarques"` // texte libre de la consultation
	Lignes         []LigneOrdonnance `json:"lignes"`
	Total          int64             `json:"total"` // montant délivré
}

const colonnesOrdonnance = `o.id, o.consultation_id, o.patient_id, p.numero, p.nom, p.post_nom, p.prenom, p.sexe,
	p.date_naissance, o.medecin_id, u.nom_complet, o.statut, o.cree_le, o.emise_le, o.delivree_le, o.delivree_par,
	c.ordonnance_sortie
	FROM ordonnances o JOIN patients p ON p.id = o.patient_id JOIN utilisateurs u ON u.id = o.medecin_id
	JOIN consultations c ON c.id = o.consultation_id`

func scannerOrdonnance(s interface{ Scan(...any) error }) (*Ordonnance, error) {
	var o Ordonnance
	var i patients.Identite
	err := s.Scan(&o.ID, &o.ConsultationID, &o.Patient.ID, &o.Patient.Numero, &i.Nom, &i.PostNom, &i.Prenom,
		&o.Patient.Sexe, &i.DateNaissance, &o.MedecinID, &o.Medecin, &o.Statut, &o.CreeLe, &o.EmiseLe,
		&o.DelivreeLe, &o.DelivreePar, &o.Remarques)
	if err != nil {
		return nil, err
	}
	o.Patient.NomComplet = i.NomComplet()
	o.Patient.Age = i.Age(maintenant())
	return &o, nil
}

func lignes(db *sql.DB, ordonnanceID int64) ([]LigneOrdonnance, error) {
	rows, err := db.Query(`SELECT l.id, l.produit_id, l.libelle, l.posologie, l.voie, l.duree, l.quantite,
		l.quantite_delivree, l.prix_unitaire, coalesce(p.unite, ''), coalesce(p.prix_vente, 0),
		coalesce((SELECT sum(quantite) FROM lots WHERE produit_id = l.produit_id AND peremption >= ?), 0)
		FROM lignes_ordonnance l LEFT JOIN produits p ON p.id = l.produit_id
		WHERE l.ordonnance_id = ? ORDER BY l.ordre`, aujourdhui(), ordonnanceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	res := []LigneOrdonnance{}
	for rows.Next() {
		var l LigneOrdonnance
		if err := rows.Scan(&l.ID, &l.ProduitID, &l.Libelle, &l.Posologie, &l.Voie, &l.Duree, &l.Quantite,
			&l.QuantiteDelivree, &l.PrixUnitaire, &l.Unite, &l.PrixVente, &l.Stock); err != nil {
			return nil, err
		}
		res = append(res, l)
	}
	return res, rows.Err()
}

func completerOrdonnance(db *sql.DB, o *Ordonnance) error {
	var err error
	if o.Lignes, err = lignes(db, o.ID); err != nil {
		return err
	}
	for _, l := range o.Lignes {
		o.Total += l.QuantiteDelivree * l.PrixUnitaire
	}
	return nil
}

// LireOrdonnance renvoie une ordonnance et ses lignes.
func LireOrdonnance(db *sql.DB, id int64) (*Ordonnance, error) {
	o, err := scannerOrdonnance(db.QueryRow(`SELECT `+colonnesOrdonnance+` WHERE o.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrIntrouvable
	}
	if err != nil {
		return nil, err
	}
	return o, completerOrdonnance(db, o)
}

// OrdonnancesPatient renvoie les ordonnances émises pour un patient (pas
// celles que le médecin rédige encore), la plus récente d'abord.
func OrdonnancesPatient(db *sql.DB, patientID int64) ([]Ordonnance, error) {
	rows, err := db.Query(`SELECT `+colonnesOrdonnance+` WHERE o.patient_id = ? AND o.statut <> 'redaction'
		ORDER BY coalesce(o.emise_le, o.cree_le) DESC, o.id DESC`, patientID)
	if err != nil {
		return nil, err
	}
	var res []Ordonnance
	for rows.Next() {
		o, err := scannerOrdonnance(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		res = append(res, *o)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range res {
		if err := completerOrdonnance(db, &res[i]); err != nil {
			return nil, err
		}
	}
	return res, nil
}

// OrdonnanceDeConsultation renvoie l'ordonnance de la consultation, ou
// nil s'il n'y en a pas.
func OrdonnanceDeConsultation(db *sql.DB, consultationID int64) (*Ordonnance, error) {
	o, err := scannerOrdonnance(db.QueryRow(`SELECT `+colonnesOrdonnance+` WHERE o.consultation_id = ?`, consultationID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return o, completerOrdonnance(db, o)
}

// ---------- Rédaction (médecin) ----------

func (l *LigneOrdonnance) nettoyer(n int) error {
	for _, v := range []*string{&l.Libelle, &l.Posologie, &l.Voie, &l.Duree} {
		*v = strings.Join(strings.Fields(*v), " ")
		if utf8.RuneCountInString(*v) > 200 {
			return ErreurSaisie(fmt.Sprintf("Ligne %d de l'ordonnance : texte trop long (200 caractères au maximum).", n))
		}
	}
	if l.Quantite < 0 || l.Quantite > 10000 {
		return ErreurSaisie(fmt.Sprintf("Ligne %d de l'ordonnance : quantité impossible.", n))
	}
	return nil
}

// DefinirOrdonnance remplace les lignes de l'ordonnance d'une
// consultation ouverte, écrite par ce médecin. Une liste vide efface
// l'ordonnance.
func DefinirOrdonnance(db *sql.DB, consultationID, medecinID int64, liste []LigneOrdonnance) (*Ordonnance, error) {
	if len(liste) > MaxLignes {
		return nil, ErreurSaisie(fmt.Sprintf("%d médicaments au maximum par ordonnance.", MaxLignes))
	}
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var auteur, patientID int64
	var statut string
	err = tx.QueryRow(`SELECT medecin_id, patient_id, statut FROM consultations WHERE id = ?`, consultationID).
		Scan(&auteur, &patientID, &statut)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrIntrouvable
	}
	if err != nil {
		return nil, err
	}
	if auteur != medecinID {
		return nil, ErrPasAuteur
	}
	if statut != "ouverte" {
		return nil, ErreurSaisie("Cette consultation est clôturée : son ordonnance ne peut plus changer.")
	}
	for i := range liste {
		l := &liste[i]
		if err := l.nettoyer(i + 1); err != nil {
			return nil, err
		}
		if l.ProduitID != nil {
			var p Produit
			err := tx.QueryRow(`SELECT nom, dosage, forme, actif FROM produits WHERE id = ?`, *l.ProduitID).
				Scan(&p.Nom, &p.Dosage, &p.Forme, &p.Actif)
			if errors.Is(err, sql.ErrNoRows) || (err == nil && !p.Actif) {
				return nil, ErreurSaisie(fmt.Sprintf("Ligne %d : ce produit n'est plus au catalogue de la pharmacie.", i+1))
			}
			if err != nil {
				return nil, err
			}
			l.Libelle = p.Libelle()
			if l.Quantite == 0 {
				return nil, ErreurSaisie(fmt.Sprintf("Ligne %d : indiquez la quantité de %s à délivrer.", i+1, l.Libelle))
			}
		}
		if l.Libelle == "" {
			return nil, ErreurSaisie(fmt.Sprintf("Ligne %d : écrivez le nom du médicament.", i+1))
		}
		if l.Posologie == "" {
			return nil, ErreurSaisie(fmt.Sprintf("Ligne %d : indiquez la posologie de %s.", i+1, l.Libelle))
		}
	}

	var id int64
	err = tx.QueryRow(`SELECT id FROM ordonnances WHERE consultation_id = ?`, consultationID).Scan(&id)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if id != 0 {
		if _, err := tx.Exec(`DELETE FROM lignes_ordonnance WHERE ordonnance_id = ?`, id); err != nil {
			return nil, err
		}
	}
	if len(liste) == 0 {
		if id != 0 {
			if _, err := tx.Exec(`DELETE FROM ordonnances WHERE id = ?`, id); err != nil {
				return nil, err
			}
		}
		return nil, tx.Commit()
	}
	if id == 0 {
		res, err := tx.Exec(`INSERT INTO ordonnances (consultation_id, patient_id, medecin_id, cree_le) VALUES (?, ?, ?, ?)`,
			consultationID, patientID, medecinID, horodatage())
		if err != nil {
			return nil, err
		}
		id, _ = res.LastInsertId()
	}
	for i, l := range liste {
		if _, err := tx.Exec(`INSERT INTO lignes_ordonnance (ordonnance_id, produit_id, libelle, posologie, voie, duree,
			quantite, ordre) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, id, l.ProduitID, l.Libelle, l.Posologie, l.Voie, l.Duree,
			l.Quantite, i); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return LireOrdonnance(db, id)
}

// Emettre envoie l'ordonnance de la consultation à la pharmacie ; elle
// est appelée à la clôture de la consultation, dans sa transaction. Une
// ordonnance sans produit du catalogue n'a rien à délivrer ici.
func Emettre(tx *sql.Tx, consultationID int64, now string) error {
	_, err := tx.Exec(`UPDATE ordonnances SET emise_le = ?, statut = CASE
			WHEN EXISTS (SELECT 1 FROM lignes_ordonnance WHERE ordonnance_id = ordonnances.id AND produit_id IS NOT NULL)
			THEN 'a_delivrer' ELSE 'hors_pharmacie' END
		WHERE consultation_id = ? AND statut = 'redaction'`, now, consultationID)
	return err
}

// ---------- Délivrance (pharmacien) ----------

// ADelivrer renvoie les ordonnances qui attendent la pharmacie, la plus
// ancienne d'abord, puis celles traitées depuis « depuis ».
func ADelivrer(db *sql.DB, depuis string) ([]Ordonnance, error) {
	rows, err := db.Query(`SELECT `+colonnesOrdonnance+`
		WHERE o.statut = 'a_delivrer' OR (o.statut IN ('delivree', 'partielle', 'non_delivree') AND o.delivree_le >= ?)
		ORDER BY o.statut <> 'a_delivrer', CASE WHEN o.statut = 'a_delivrer' THEN o.emise_le END, o.delivree_le DESC
		LIMIT 200`, depuis)
	if err != nil {
		return nil, err
	}
	var res []*Ordonnance
	for rows.Next() {
		o, err := scannerOrdonnance(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		res = append(res, o)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	liste := []Ordonnance{}
	for _, o := range res {
		if err := completerOrdonnance(db, o); err != nil {
			return nil, err
		}
		liste = append(liste, *o)
	}
	return liste, nil
}

// Delivrance est la quantité donnée pour une ligne.
type Delivrance struct {
	LigneID  int64 `json:"ligneId"`
	Quantite int64 `json:"quantite"`
}

// Delivrer délivre l'ordonnance : le stock baisse, lot par lot, et le
// prix de chaque produit est figé pour la caisse. Une quantité nulle
// laisse la ligne non délivrée (rupture, ou le patient achète ailleurs).
// Une ordonnance n'est délivrée qu'une fois.
func Delivrer(db *sql.DB, id int64, liste []Delivrance, par string) (*Ordonnance, error) {
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var statut string
	err = tx.QueryRow(`SELECT statut FROM ordonnances WHERE id = ?`, id).Scan(&statut)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrIntrouvable
	}
	if err != nil {
		return nil, err
	}
	if statut != "a_delivrer" {
		return nil, ErreurSaisie("Cette ordonnance a déjà été traitée par la pharmacie.")
	}
	voulu := map[int64]int64{}
	for _, d := range liste {
		voulu[d.LigneID] = d.Quantite
	}
	rows, err := tx.Query(`SELECT id, produit_id, libelle, quantite FROM lignes_ordonnance
		WHERE ordonnance_id = ? AND produit_id IS NOT NULL ORDER BY ordre`, id)
	if err != nil {
		return nil, err
	}
	type ligne struct {
		id, produit, prescrite int64
		libelle                string
	}
	var aServir []ligne
	for rows.Next() {
		var l ligne
		if err := rows.Scan(&l.id, &l.produit, &l.libelle, &l.prescrite); err != nil {
			rows.Close()
			return nil, err
		}
		aServir = append(aServir, l)
	}
	rows.Close()
	now := horodatage()
	completes, donnees := 0, 0
	for _, l := range aServir {
		q := voulu[l.id]
		if q < 0 || q > l.prescrite {
			return nil, ErreurSaisie(fmt.Sprintf("%s : la quantité délivrée doit être entre 0 et %d (quantité prescrite).", l.libelle, l.prescrite))
		}
		if q == 0 {
			continue
		}
		if err := sortir(tx, l.produit, q, "delivrance", &id, nil, par, now); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(`UPDATE lignes_ordonnance SET quantite_delivree = ?,
			prix_unitaire = (SELECT prix_vente FROM produits WHERE id = ?) WHERE id = ?`, q, l.produit, l.id); err != nil {
			return nil, err
		}
		donnees++
		if q == l.prescrite {
			completes++
		}
	}
	nouveau := "partielle"
	switch {
	case donnees == 0:
		nouveau = "non_delivree"
	case completes == len(aServir):
		nouveau = "delivree"
	}
	if _, err := tx.Exec(`UPDATE ordonnances SET statut = ?, delivree_le = ?, delivree_par = ? WHERE id = ?`,
		nouveau, now, par, id); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return LireOrdonnance(db, id)
}
