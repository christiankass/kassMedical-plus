// Package statistiques calcule les chiffres du tableau de bord du
// directeur : consultations, patients reçus, occupation des lits,
// recettes, principaux diagnostics et médicaments en rupture.
//
// Ce ne sont que des totaux : aucun nom de patient, aucun dossier. Les
// jours sont des jours locaux de la clinique ; les horodatages de la base
// sont en UTC.
package statistiques

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/parametres"
	"github.com/christiankass/kassmedical-plus/internal/pharmacie"
)

// ErreurSaisie est une erreur due à la saisie, montrable telle quelle.
type ErreurSaisie = parametres.ErreurSaisie

// maintenant est remplacée dans les tests.
var maintenant = time.Now

// NombreDiagnostics est la longueur du classement des diagnostics.
const NombreDiagnostics = 10

// Point est la valeur d'un jour du mois.
type Point struct {
	Jour   string `json:"jour"` // AAAA-MM-JJ
	Valeur int64  `json:"valeur"`
}

// Ligne est une ligne d'un classement.
type Ligne struct {
	Code    string `json:"code,omitempty"`
	Libelle string `json:"libelle"`
	Nombre  int64  `json:"nombre"`
}

// Jour résume la journée en cours.
type Jour struct {
	Consultations int64 `json:"consultations"`
	Patients      int64 `json:"patients"` // passages à l'accueil
	Encaisse      int64 `json:"encaisse"`
	Admissions    int64 `json:"admissions"`
}

// Consultations du mois.
type Consultations struct {
	Total         int64   `json:"total"`
	MoisPrecedent int64   `json:"moisPrecedent"`
	ParJour       []Point `json:"parJour"`
	ParMedecin    []Ligne `json:"parMedecin"`
}

// Patients du mois.
type Patients struct {
	Passages int64 `json:"passages"` // venues enregistrées à l'accueil
	Nouveaux int64 `json:"nouveaux"` // fiches créées
}

// Service est l'occupation des lits d'un service, aujourd'hui.
type Service struct {
	Nom     string `json:"nom"`
	Lits    int64  `json:"lits"`
	Occupes int64  `json:"occupes"`
}

// Lits : occupation aujourd'hui et sur le mois.
type Lits struct {
	Actifs       int64     `json:"actifs"`
	Occupes      int64     `json:"occupes"`
	Taux         int64     `json:"taux"`     // % aujourd'hui
	TauxMois     int64     `json:"tauxMois"` // % moyen des jours du mois
	Admissions   int64     `json:"admissions"`
	Sorties      int64     `json:"sorties"`
	DureeMoyenne float64   `json:"dureeMoyenne"` // jours, séjours sortis dans le mois
	ParService   []Service `json:"parService"`
}

// Source est ce qui a été facturé dans le mois pour une sorte de
// prestation (consultations, examens…), avant remise.
type Source struct {
	Source  string `json:"source"`
	Libelle string `json:"libelle"`
	Montant int64  `json:"montant"`
}

// Recettes du mois, en monnaie principale.
type Recettes struct {
	Encaisse       int64    `json:"encaisse"` // remboursements déduits
	MoisPrecedent  int64    `json:"moisPrecedent"`
	ParJour        []Point  `json:"parJour"`
	Facture        int64    `json:"facture"` // total des factures du mois, remises déduites
	ParSource      []Source `json:"parSource"`
	Remises        int64    `json:"remises"`
	PartOrganismes int64    `json:"partOrganismes"`
	ResteAPayer    int64    `json:"resteAPayer"` // dû par les patients, toutes factures ouvertes
}

// Stock : médicaments en rupture ou sous le stock de sécurité, lots
// périmés ou qui périment bientôt.
type Stock struct {
	Ruptures         []pharmacie.Alerte `json:"ruptures"`
	Perimes          int64              `json:"perimes"`
	PeremptionProche int64              `json:"peremptionProche"`
}

// Tableau est le tableau de bord d'un mois.
type Tableau struct {
	Mois          string        `json:"mois"` // AAAA-MM
	EnCours       bool          `json:"enCours"`
	Monnaie       string        `json:"monnaie"`
	Aujourdhui    Jour          `json:"aujourdhui"`
	Consultations Consultations `json:"consultations"`
	Patients      Patients      `json:"patients"`
	Lits          Lits          `json:"lits"`
	Recettes      Recettes      `json:"recettes"`
	Diagnostics   []Ligne       `json:"diagnostics"`
	Stock         Stock         `json:"stock"`
}

// LibellesSource nomme les sortes de lignes de facture.
var LibellesSource = map[string]string{
	"consultation":     "Consultations",
	"examen":           "Examens",
	"ordonnance":       "Médicaments (ordonnances)",
	"vente":            "Ventes au comptoir",
	"acte":             "Actes",
	"sejour":           "Hospitalisation",
	"teleconsultation": "Téléconsultations",
}

var ordreSources = []string{"consultation", "teleconsultation", "examen", "ordonnance", "vente", "acte", "sejour"}

// periode est un mois local et ses bornes en UTC.
type periode struct {
	debut, fin time.Time // fin exclue
}

func (p periode) bornes() (string, string) {
	return p.debut.UTC().Format(time.RFC3339), p.fin.UTC().Format(time.RFC3339)
}

// jours renvoie les jours du mois jusqu'à aujourd'hui compris.
func (p periode) jours() []string {
	auj := jourLocal(maintenant())
	var res []string
	for d := p.debut; d.Before(p.fin); d = d.AddDate(0, 0, 1) {
		j := d.Format(time.DateOnly)
		if j > auj {
			break
		}
		res = append(res, j)
	}
	return res
}

func jourLocal(t time.Time) string { return t.In(time.Local).Format(time.DateOnly) }

// lireMois lit AAAA-MM (vide = le mois en cours).
func lireMois(mois string) (periode, error) {
	n := maintenant().In(time.Local)
	if mois == "" {
		mois = n.Format("2006-01")
	}
	d, err := time.ParseInLocation("2006-01", mois, time.Local)
	if err != nil {
		return periode{}, ErreurSaisie("Mois invalide.")
	}
	if d.After(n) {
		return periode{}, ErreurSaisie("Ce mois n'est pas encore commencé.")
	}
	return periode{debut: d, fin: d.AddDate(0, 1, 0)}, nil
}

// Lire calcule le tableau de bord du mois (AAAA-MM, vide = ce mois-ci).
func Lire(db *sql.DB, mois string) (*Tableau, error) {
	p, err := lireMois(mois)
	if err != nil {
		return nil, err
	}
	c, err := parametres.LireCoordonnees(db)
	if err != nil {
		return nil, err
	}
	t := &Tableau{Mois: p.debut.Format("2006-01"), Monnaie: c.Monnaie}
	t.EnCours = t.Mois == maintenant().In(time.Local).Format("2006-01")
	precedent := periode{debut: p.debut.AddDate(0, -1, 0), fin: p.debut}
	for _, f := range []func() error{
		func() error { return aujourdhui(db, &t.Aujourdhui) },
		func() error { return consultations(db, p, precedent, &t.Consultations) },
		func() error { return patientsRecus(db, p, &t.Patients) },
		func() error { return lits(db, p, &t.Lits) },
		func() error { return recettes(db, p, precedent, &t.Recettes) },
		func() error { return diagnostics(db, p, &t.Diagnostics) },
		func() error { return stock(db, &t.Stock) },
	} {
		if err := f(); err != nil {
			return nil, err
		}
	}
	return t, nil
}

func compter(db *sql.DB, requete string, args ...any) (int64, error) {
	var n int64
	err := db.QueryRow(requete, args...).Scan(&n)
	return n, err
}

// parJour range des horodatages (et des montants) par jour local.
func parJour(db *sql.DB, p periode, requete string, args ...any) ([]Point, int64, error) {
	rows, err := db.Query(requete, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	somme := map[string]int64{}
	var total int64
	for rows.Next() {
		var le string
		var v int64
		if err := rows.Scan(&le, &v); err != nil {
			return nil, 0, err
		}
		t, err := time.Parse(time.RFC3339, le)
		if err != nil {
			continue
		}
		somme[jourLocal(t)] += v
		total += v
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	res := []Point{}
	for _, j := range p.jours() {
		res = append(res, Point{Jour: j, Valeur: somme[j]})
	}
	return res, total, nil
}

func aujourdhui(db *sql.DB, j *Jour) error {
	n := maintenant().In(time.Local)
	d := time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.Local)
	debut, fin := periode{debut: d, fin: d.AddDate(0, 0, 1)}.bornes()
	var err error
	if j.Consultations, err = compter(db, `SELECT count(*) FROM consultations WHERE commence_le >= ? AND commence_le < ?`, debut, fin); err != nil {
		return err
	}
	if j.Patients, err = compter(db, `SELECT count(*) FROM passages WHERE jour = ? AND statut <> 'parti'`, d.Format(time.DateOnly)); err != nil {
		return err
	}
	if j.Encaisse, err = compter(db, `SELECT coalesce(sum(montant), 0) FROM paiements WHERE le >= ? AND le < ?`, debut, fin); err != nil {
		return err
	}
	j.Admissions, err = compter(db, `SELECT count(*) FROM sejours WHERE admis_le >= ? AND admis_le < ?`, debut, fin)
	return err
}

func consultations(db *sql.DB, p, precedent periode, c *Consultations) error {
	debut, fin := p.bornes()
	var err error
	if c.ParJour, c.Total, err = parJour(db, p, `SELECT commence_le, 1 FROM consultations WHERE commence_le >= ? AND commence_le < ?`, debut, fin); err != nil {
		return err
	}
	d0, f0 := precedent.bornes()
	if c.MoisPrecedent, err = compter(db, `SELECT count(*) FROM consultations WHERE commence_le >= ? AND commence_le < ?`, d0, f0); err != nil {
		return err
	}
	rows, err := db.Query(`SELECT u.nom_complet, count(*) AS n FROM consultations c JOIN utilisateurs u ON u.id = c.medecin_id
		WHERE c.commence_le >= ? AND c.commence_le < ? GROUP BY c.medecin_id ORDER BY n DESC, u.nom_complet`, debut, fin)
	if err != nil {
		return err
	}
	defer rows.Close()
	c.ParMedecin = []Ligne{}
	for rows.Next() {
		var l Ligne
		if err := rows.Scan(&l.Libelle, &l.Nombre); err != nil {
			return err
		}
		c.ParMedecin = append(c.ParMedecin, l)
	}
	return rows.Err()
}

func patientsRecus(db *sql.DB, p periode, r *Patients) error {
	debut, fin := p.bornes()
	var err error
	if r.Passages, err = compter(db, `SELECT count(*) FROM passages WHERE jour >= ? AND jour < ? AND statut <> 'parti'`,
		p.debut.Format(time.DateOnly), p.fin.Format(time.DateOnly)); err != nil {
		return err
	}
	r.Nouveaux, err = compter(db, `SELECT count(*) FROM patients WHERE cree_le >= ? AND cree_le < ?`, debut, fin)
	return err
}

// lits compte l'occupation comme la facture du séjour : un lit est
// occupé un jour si le patient y est ce jour-là, le jour de la sortie
// compris. Le taux du mois rapporte ces journées aux lits en service.
func lits(db *sql.DB, p periode, l *Lits) error {
	rows, err := db.Query(`SELECT s.nom, count(l.id), coalesce(sum(l.statut = 'occupe'), 0) FROM lits l
		JOIN services s ON s.id = l.service_id WHERE l.actif = 1 GROUP BY s.id ORDER BY s.nom COLLATE NOCASE`)
	if err != nil {
		return err
	}
	l.ParService = []Service{}
	for rows.Next() {
		var s Service
		if err := rows.Scan(&s.Nom, &s.Lits, &s.Occupes); err != nil {
			rows.Close()
			return err
		}
		l.ParService = append(l.ParService, s)
		l.Actifs += s.Lits
		l.Occupes += s.Occupes
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	l.Taux = pourcent(l.Occupes, l.Actifs)

	debut, fin := p.bornes()
	rows, err = db.Query(`SELECT admis_le, sorti_le FROM sejours WHERE admis_le < ? AND (sorti_le IS NULL OR sorti_le >= ?)`, fin, debut)
	if err != nil {
		return err
	}
	defer rows.Close()
	jours := p.jours()
	var journees, dureeTotale int64
	for rows.Next() {
		var admis string
		var sorti *string
		if err := rows.Scan(&admis, &sorti); err != nil {
			return err
		}
		ta, err := time.Parse(time.RFC3339, admis)
		if err != nil {
			continue
		}
		a, s := jourLocal(ta), jourLocal(maintenant())
		if sorti != nil {
			ts, err := time.Parse(time.RFC3339, *sorti)
			if err != nil {
				continue
			}
			s = jourLocal(ts)
			if *sorti >= debut && *sorti < fin {
				l.Sorties++
				dureeTotale += int64(len(joursEntre(a, s)))
			}
		}
		if admis >= debut {
			l.Admissions++
		}
		for _, j := range jours {
			if j >= a && j <= s {
				journees++
			}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if l.Sorties > 0 {
		l.DureeMoyenne = float64(dureeTotale*10/l.Sorties) / 10
	}
	l.TauxMois = pourcent(journees, l.Actifs*int64(len(jours)))
	return nil
}

// joursEntre liste les jours de a à b compris (AAAA-MM-JJ).
func joursEntre(a, b string) []string {
	d, err := time.Parse(time.DateOnly, a)
	if err != nil {
		return nil
	}
	var res []string
	for j := d.Format(time.DateOnly); j <= b; j = d.Format(time.DateOnly) {
		res = append(res, j)
		d = d.AddDate(0, 0, 1)
	}
	return res
}

func pourcent(n, sur int64) int64 {
	if sur <= 0 {
		return 0
	}
	return min((n*100+sur/2)/sur, 100)
}

func recettes(db *sql.DB, p, precedent periode, r *Recettes) error {
	debut, fin := p.bornes()
	var err error
	if r.ParJour, r.Encaisse, err = parJour(db, p, `SELECT le, montant FROM paiements WHERE le >= ? AND le < ?`, debut, fin); err != nil {
		return err
	}
	d0, f0 := precedent.bornes()
	if r.MoisPrecedent, err = compter(db, `SELECT coalesce(sum(montant), 0) FROM paiements WHERE le >= ? AND le < ?`, d0, f0); err != nil {
		return err
	}
	// Factures émises dans le mois, sans les pro forma ni les annulées.
	const factures = `FROM factures WHERE cree_le >= ? AND cree_le < ? AND statut NOT IN ('pro_forma', 'annulee')`
	if err := db.QueryRow(`SELECT coalesce(sum(total - remise), 0), coalesce(sum(remise), 0), coalesce(sum(part_organisme), 0) `+factures,
		debut, fin).Scan(&r.Facture, &r.Remises, &r.PartOrganismes); err != nil {
		return err
	}
	rows, err := db.Query(`SELECT source, sum(quantite * prix_unitaire) FROM lignes_facture
		WHERE facture_id IN (SELECT id `+factures+`) GROUP BY source`, debut, fin)
	if err != nil {
		return err
	}
	montants := map[string]int64{}
	for rows.Next() {
		var s string
		var m int64
		if err := rows.Scan(&s, &m); err != nil {
			rows.Close()
			return err
		}
		montants[s] = m
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	r.ParSource = []Source{}
	for _, s := range ordreSources {
		if m := montants[s]; m != 0 {
			r.ParSource = append(r.ParSource, Source{Source: s, Libelle: LibellesSource[s], Montant: m})
		}
	}
	r.ResteAPayer, err = compter(db, `SELECT coalesce(sum(part_patient - paye), 0) FROM factures WHERE statut IN ('a_payer', 'partielle')`)
	return err
}

// diagnostics classe les diagnostics principaux des consultations du
// mois. Sans code CIM-10, on regroupe par libellé.
func diagnostics(db *sql.DB, p periode, res *[]Ligne) error {
	debut, fin := p.bornes()
	rows, err := db.Query(`SELECT d.code, min(d.libelle), count(*) AS n FROM diagnostics d
		JOIN consultations c ON c.id = d.consultation_id
		WHERE d.principal = 1 AND c.commence_le >= ? AND c.commence_le < ?
		GROUP BY CASE WHEN d.code <> '' THEN upper(d.code) ELSE lower(trim(d.libelle)) END
		ORDER BY n DESC, d.code LIMIT ?`, debut, fin, NombreDiagnostics)
	if err != nil {
		return err
	}
	defer rows.Close()
	*res = []Ligne{}
	for rows.Next() {
		var l Ligne
		if err := rows.Scan(&l.Code, &l.Libelle, &l.Nombre); err != nil {
			return err
		}
		*res = append(*res, l)
	}
	return rows.Err()
}

func stock(db *sql.DB, s *Stock) error {
	alertes, err := pharmacie.Alertes(db)
	if err != nil {
		return fmt.Errorf("alertes du stock : %w", err)
	}
	s.Ruptures = []pharmacie.Alerte{}
	for _, a := range alertes {
		switch a.Type {
		case "rupture", "stock_bas":
			s.Ruptures = append(s.Ruptures, a)
		case "perime":
			s.Perimes++
		case "peremption_proche":
			s.PeremptionProche++
		}
	}
	return nil
}

// Resume garde les grands chiffres d'un mois, ceux qu'on compare entre
// les sites d'un groupe.
type Resume struct {
	Mois          string `json:"mois"` // AAAA-MM
	Monnaie       string `json:"monnaie"`
	Consultations int64  `json:"consultations"`
	Passages      int64  `json:"passages"`
	Nouveaux      int64  `json:"nouveaux"`
	LitsActifs    int64  `json:"litsActifs"`
	LitsOccupes   int64  `json:"litsOccupes"` // aujourd'hui
	TauxLits      int64  `json:"tauxLits"`    // % moyen du mois
	Admissions    int64  `json:"admissions"`
	Encaisse      int64  `json:"encaisse"`
	Facture       int64  `json:"facture"`
	ResteAPayer   int64  `json:"resteAPayer"`
	Ruptures      int64  `json:"ruptures"`
}

// Resumer calcule le résumé d'un mois (AAAA-MM, vide = ce mois-ci).
func Resumer(db *sql.DB, mois string) (*Resume, error) {
	t, err := Lire(db, mois)
	if err != nil {
		return nil, err
	}
	return &Resume{
		Mois:          t.Mois,
		Monnaie:       t.Monnaie,
		Consultations: t.Consultations.Total,
		Passages:      t.Patients.Passages,
		Nouveaux:      t.Patients.Nouveaux,
		LitsActifs:    t.Lits.Actifs,
		LitsOccupes:   t.Lits.Occupes,
		TauxLits:      t.Lits.TauxMois,
		Admissions:    t.Lits.Admissions,
		Encaisse:      t.Recettes.Encaisse,
		Facture:       t.Recettes.Facture,
		ResteAPayer:   t.Recettes.ResteAPayer,
		Ruptures:      int64(len(t.Stock.Ruptures)),
	}, nil
}

// MoisDuGroupe donne les mois dont les sites s'échangent les chiffres :
// ce mois-ci et le précédent (utile les premiers jours du mois).
func MoisDuGroupe() []string {
	n := maintenant().In(time.Local)
	d := time.Date(n.Year(), n.Month(), 1, 12, 0, 0, 0, time.Local)
	return []string{d.Format("2006-01"), d.AddDate(0, -1, 0).Format("2006-01")}
}

// Additionner fait le total des résumés d'un même mois. Les montants ne
// s'additionnent que si tous les sites comptent dans la même monnaie
// (sinon Monnaie est vide et les montants restent à zéro).
func Additionner(mois string, l []*Resume) *Resume {
	t := &Resume{Mois: mois}
	monnaie, memeMonnaie, joursLits := "", true, int64(0)
	for i, r := range l {
		if i == 0 {
			monnaie = r.Monnaie
		} else if r.Monnaie != monnaie {
			memeMonnaie = false
		}
		t.Consultations += r.Consultations
		t.Passages += r.Passages
		t.Nouveaux += r.Nouveaux
		t.LitsActifs += r.LitsActifs
		t.LitsOccupes += r.LitsOccupes
		joursLits += r.TauxLits * r.LitsActifs
		t.Admissions += r.Admissions
		t.Encaisse += r.Encaisse
		t.Facture += r.Facture
		t.ResteAPayer += r.ResteAPayer
		t.Ruptures += r.Ruptures
	}
	if t.LitsActifs > 0 {
		// Moyenne pondérée par le nombre de lits de chaque site.
		t.TauxLits = (joursLits + t.LitsActifs/2) / t.LitsActifs
	}
	if memeMonnaie {
		t.Monnaie = monnaie
	} else {
		t.Encaisse, t.Facture, t.ResteAPayer = 0, 0, 0
	}
	return t
}
